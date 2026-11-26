package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

// fake 钉钉服务端:只记录请求,不发真实请求。
func TestSendDingMarkdownSuccess(t *testing.T) {
	var gotMethod, gotCT, gotURI string
	var gotBody map[string]interface{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotCT, gotURI = r.Method, r.Header.Get("Content-Type"), r.RequestURI
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok"}`))
	}))
	defer srv.Close()

	// 真实钉钉 webhook 自带 ?access_token=...,无密钥时 URL 应原样发出
	webhook := srv.URL + "?access_token=faketoken"
	if err := sendDingMarkdown(webhook, "", "测试标题", "测试正文"); err != nil {
		t.Fatalf("sendDingMarkdown 返回错误: %v", err)
	}
	if gotMethod != http.MethodPost {
		t.Errorf("请求方法 = %q, want POST", gotMethod)
	}
	if gotCT != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", gotCT)
	}
	if gotURI != "/?access_token=faketoken" {
		t.Errorf("无密钥时 URL 应原样发出,实际 RequestURI = %q", gotURI)
	}
	if gotBody["msgtype"] != "markdown" {
		t.Errorf("msgtype = %v, want markdown", gotBody["msgtype"])
	}
	md, ok := gotBody["markdown"].(map[string]interface{})
	if !ok {
		t.Fatalf("缺少 markdown 字段: %v", gotBody)
	}
	if md["title"] != "测试标题" || md["text"] != "测试正文" {
		t.Errorf("markdown 内容 = %v, want title/测试标题 text/测试正文", md)
	}
}

func TestSendDingMarkdownSigned(t *testing.T) {
	var gotTS, gotSign string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotTS = r.URL.Query().Get("timestamp")
		gotSign = r.URL.Query().Get("sign")
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok"}`))
	}))
	defer srv.Close()

	if err := sendDingMarkdown(srv.URL+"?access_token=faketoken", "testsecret", "T", "B"); err != nil {
		t.Fatalf("sendDingMarkdown 返回错误: %v", err)
	}
	ts, err := strconv.ParseInt(gotTS, 10, 64)
	if err != nil || ts <= 0 {
		t.Fatalf("timestamp 参数缺失或非法: %q", gotTS)
	}
	if gotSign == "" {
		t.Fatal("有密钥时 URL 应带 sign 参数")
	}
	// 用公开的签名算法重算,验证 URL 上的签名与时间戳匹配
	if want := signDing("testsecret", ts); gotSign != want {
		t.Errorf("sign = %q, want %q (按 timestamp %d 重算)", gotSign, want, ts)
	}
}

func TestSendDingMarkdownHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("boom"))
	}))
	defer srv.Close()

	err := sendDingMarkdown(srv.URL, "", "T", "B")
	if err == nil {
		t.Fatal("HTTP 500 应返回错误")
	}
	if !strings.Contains(err.Error(), "dingtalk http 500") || !strings.Contains(err.Error(), "boom") {
		t.Errorf("错误信息应含状态码与响应体,实际: %v", err)
	}
}

func TestSendDingMarkdownErrcode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"errcode":310000,"errmsg":"keywords not found"}`))
	}))
	defer srv.Close()

	err := sendDingMarkdown(srv.URL, "", "T", "B")
	if err == nil {
		t.Fatal("钉钉 errcode 非 0 应返回错误(HTTP 200 也不代表成功)")
	}
	if !strings.Contains(err.Error(), "dingtalk errcode 310000") {
		t.Errorf("错误信息应含 errcode,实际: %v", err)
	}
}

func TestSendDingMarkdownInvalidJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`not-json`))
	}))
	defer srv.Close()

	// 当前行为:HTTP 200 且响应体不是 JSON 时按成功处理
	if err := sendDingMarkdown(srv.URL, "", "T", "B"); err != nil {
		t.Errorf("非 JSON 的 200 响应应按成功处理,实际错误: %v", err)
	}
}

func TestSendDingMarkdownUnreachable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close() // 端口已关闭,模拟 webhook 不可达

	if err := sendDingMarkdown(url, "", "T", "B"); err == nil {
		t.Error("webhook 不可达应返回错误")
	}
}
