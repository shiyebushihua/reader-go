package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"readergo/internal/importer"
	"strings"
	"time"
)

func (s *Server) importBook(w http.ResponseWriter, r *http.Request) error {
	select {
	case s.imports <- struct{}{}:
		defer func() { <-s.imports }()
	default:
		return fail(429, "IMPORT_BUSY", "已有导入正在处理，请稍后重试")
	}
	r.Body = http.MaxBytesReader(w, r.Body, 101<<20)
	mr, e := r.MultipartReader()
	if e != nil {
		return fail(400, "UPLOAD", "请使用文件上传")
	}
	var tmp *os.File
	var filename string
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fail(413, "UPLOAD_LIMIT", "上传格式错误或超过大小限制")
		}
		if part.FormName() != "file" {
			part.Close()
			continue
		}
		filename = part.FileName()
		ext := strings.ToLower(filepath.Ext(filename))
		if ext != ".txt" && ext != ".epub" {
			part.Close()
			return fail(400, "FORMAT", "仅支持 TXT 和 EPUB")
		}
		tmp, e = os.CreateTemp(filepath.Join(s.cfg.DataDir, "tmp"), "upload-*")
		if e != nil {
			return e
		}
		defer os.Remove(tmp.Name())
		n, err := io.Copy(tmp, io.LimitReader(part, (100<<20)+1))
		tmp.Close()
		part.Close()
		if err != nil || n > 100<<20 {
			return fail(413, "UPLOAD_LIMIT", "文件超过 100 MiB 或上传中断")
		}
		break
	}
	if tmp == nil {
		return fail(400, "UPLOAD", "请选择文件")
	}
	parsed, e := importer.Parse(r.Context(), tmp.Name(), filename)
	if e != nil {
		return fail(422, "IMPORT_PARSE", "解析失败："+clip(e.Error(), 250))
	}
	if len(parsed.Chapters) == 0 || len(parsed.Chapters) > 20000 {
		return fail(422, "CHAPTERS", "章节数量无效")
	}
	b := Book{ID: id(), Title: parsed.Title, Author: parsed.Author, Kind: parsed.Kind, ChapterCount: len(parsed.Chapters), CreatedAt: time.Now().UTC()}
	if e = validateBook(b); e != nil {
		return e
	}
	file, e := os.Open(tmp.Name())
	if e != nil {
		return e
	}
	hash := sha256.New()
	_, e = io.Copy(hash, file)
	file.Close()
	if e != nil {
		return e
	}
	identity := hex.EncodeToString(hash.Sum(nil))
	dir := filepath.Join(s.cfg.DataDir, "books", b.ID)
	if e = os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	committed := false
	defer func() {
		if !committed {
			os.RemoveAll(dir)
		}
	}()
	tx, e := s.db.BeginTx(r.Context(), nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = insertBook(r.Context(), tx, current(r).ID, b, identity); e != nil {
		return e
	}
	records := make([]chapterRecord, len(parsed.Chapters))
	for i, c := range parsed.Chapters {
		if e = r.Context().Err(); e != nil {
			return e
		}
		cid := id()
		if len(c.Content) > 10<<20 {
			return fail(422, "CHAPTER_SIZE", "单章超过 10 MiB 限制")
		}
		if e = os.WriteFile(filepath.Join(dir, cid+".txt"), []byte(c.Content), 0600); e != nil {
			return e
		}
		records[i] = chapterRecord{ID: cid, Ordinal: i, Title: c.Title, URL: ""}
	}
	if e = batchInsertChapterRecords(r.Context(), tx, b.ID, records); e != nil {
		return e
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	committed = true
	respond(w, b)
	return nil
}

func (s *Server) exportBook(w http.ResponseWriter, r *http.Request) error {
	b, e := s.book(r.Context(), current(r).ID, r.PathValue("id"))
	if e != nil {
		return e
	}
	rows, e := s.db.QueryContext(r.Context(), "SELECT id, ordinal, title FROM chapters WHERE book_id=? ORDER BY ordinal ASC", b.ID)
	if e != nil {
		return e
	}
	defer rows.Close()

	type chInfo struct {
		id      string
		ordinal int
		title   string
	}
	var chs []chInfo
	for rows.Next() {
		var ci chInfo
		if err := rows.Scan(&ci.id, &ci.ordinal, &ci.title); err == nil {
			chs = append(chs, ci)
		}
	}
	if len(chs) == 0 {
		return fail(400, "NO_CHAPTERS", "该书籍无章节可供导出")
	}

	filename := b.Title
	if filename == "" {
		filename = "novel"
	}
	encodedFilename := url.PathEscape(filename + ".txt")

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s.txt\"; filename*=UTF-8''%s", filename, encodedFilename))

	var buf bytes.Buffer
	buf.WriteString("《" + b.Title + "》\r\n")
	if b.Author != "" {
		buf.WriteString("作者：" + b.Author + "\r\n")
	}
	if b.Intro != "" {
		buf.WriteString("简介：" + strings.ReplaceAll(b.Intro, "\n", "\r\n") + "\r\n")
	}
	buf.WriteString("\r\n" + strings.Repeat("=", 40) + "\r\n\r\n")
	w.Write(buf.Bytes())

	cacheDir := filepath.Join(s.cfg.DataDir, "cache", "books", b.ID)
	if b.Kind != "online" {
		cacheDir = filepath.Join(s.cfg.DataDir, "books", b.ID)
	}
	for _, ci := range chs {
		var chBuf bytes.Buffer
		chBuf.WriteString(ci.title + "\r\n\r\n")

		cacheFile := filepath.Join(cacheDir, ci.id+".txt")
		if contentBytes, err := os.ReadFile(cacheFile); err == nil && len(contentBytes) > 0 {
			chBuf.Write(contentBytes)
		} else {
			chBuf.WriteString("（本章暂未缓存至本地）")
		}
		chBuf.WriteString("\r\n\r\n" + strings.Repeat("-", 30) + "\r\n\r\n")
		w.Write(chBuf.Bytes())
	}

	return nil
}
