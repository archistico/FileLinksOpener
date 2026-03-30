package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestCleanOptionsText(t *testing.T) {
	input := "\n  {\n    \"a\": 1\n  }\n\n"
	got := cleanOptionsText(input)
	want := "{\n    \"a\": 1\n  }"

	if got != want {
		t.Fatalf("cleanOptionsText() = %q, want %q", got, want)
	}
}

func TestValidateOpt(t *testing.T) {
	tests := []struct {
		name    string
		input   interface{}
		want    int
		wantErr bool
	}{
		{"nil", nil, 0, false},
		{"float64", float64(1), 1, false},
		{"string number", "5", 5, false},
		{"empty string", "", 0, false},
		{"invalid string", "abc", 0, true},
		{"invalid type", true, 0, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := validateOpt(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("validateOpt(%v) expected error, got nil", tt.input)
				}
				return
			}
			if err != nil {
				t.Fatalf("validateOpt(%v) unexpected error: %v", tt.input, err)
			}
			if got != tt.want {
				t.Fatalf("validateOpt(%v) = %d, want %d", tt.input, got, tt.want)
			}
		})
	}
}

func TestFileURIToWindowsPath(t *testing.T) {
	tests := []struct {
		name    string
		input   interface{}
		want    string
		wantErr bool
	}{
		{
			name:    "local file uri",
			input:   "file:///C:/Temp/test.txt",
			want:    `C:\Temp\test.txt`,
			wantErr: false,
		},
		{
			name:    "uri with spaces",
			input:   "file:///C:/My%20Folder/test.txt",
			want:    `C:\My Folder\test.txt`,
			wantErr: false,
		},
		{
			name:    "unc path",
			input:   "file://server/share/folder/file.txt",
			want:    `\\server\share\folder\file.txt`,
			wantErr: false,
		},
		{
			name:    "invalid scheme",
			input:   "https://example.com/a.txt",
			wantErr: true,
		},
		{
			name:    "empty string",
			input:   "",
			wantErr: true,
		},
		{
			name:    "non string",
			input:   123,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := fileURIToWindowsPath(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("fileURIToWindowsPath(%v) expected error, got nil", tt.input)
				}
				return
			}
			if err != nil {
				t.Fatalf("fileURIToWindowsPath(%v) unexpected error: %v", tt.input, err)
			}
			if got != tt.want {
				t.Fatalf("fileURIToWindowsPath(%v) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestGetOptionsFilePath_FromEnv(t *testing.T) {
	origGetenv := getenvFn
	origBaseDir := getBaseDirFn
	defer func() {
		getenvFn = origGetenv
		getBaseDirFn = origBaseDir
	}()

	getenvFn = func(key string) string {
		if key == "FLO_OPTIONS_FILE" {
			return `options.json`
		}
		return ""
	}

	getBaseDirFn = func() (string, error) {
		t.Fatal("getBaseDirFn should not be called when env is set")
		return "", nil
	}

	got, err := getOptionsFilePath()
	if err != nil {
		t.Fatalf("getOptionsFilePath() unexpected error: %v", err)
	}

	want := `options.json`
	if got != want {
		t.Fatalf("getOptionsFilePath() = %q, want %q", got, want)
	}
}

func TestGetOptionsFilePath_FromBaseDir(t *testing.T) {
	origGetenv := getenvFn
	origBaseDir := getBaseDirFn
	defer func() {
		getenvFn = origGetenv
		getBaseDirFn = origBaseDir
	}()

	getenvFn = func(key string) string {
		return ""
	}

	getBaseDirFn = func() (string, error) {
		return `C:\Program Files\File Links Opener`, nil
	}

	got, err := getOptionsFilePath()
	if err != nil {
		t.Fatalf("getOptionsFilePath() unexpected error: %v", err)
	}

	want := `C:\Program Files\File Links Opener\options.json`
	if got != want {
		t.Fatalf("getOptionsFilePath() = %q, want %q", got, want)
	}
}

func TestHandleGetOptions_NotFound(t *testing.T) {
	origSend := sendMessageFn
	origStat := statFn
	origReadFile := readFileFn
	origGetenv := getenvFn
	origBaseDir := getBaseDirFn
	defer func() {
		sendMessageFn = origSend
		statFn = origStat
		readFileFn = origReadFile
		getenvFn = origGetenv
		getBaseDirFn = origBaseDir
	}()

	var sent []ResponseMessage

	sendMessageFn = func(content interface{}) {
		msg, ok := content.(ResponseMessage)
		if !ok {
			t.Fatalf("unexpected type sent: %T", content)
		}
		sent = append(sent, msg)
	}

	getenvFn = func(key string) string { return "" }
	getBaseDirFn = func() (string, error) { return `C:\X`, nil }
	statFn = func(name string) (fs.FileInfo, error) {
		return nil, os.ErrNotExist
	}
	readFileFn = func(name string) ([]byte, error) {
		t.Fatal("readFileFn should not be called when file does not exist")
		return nil, nil
	}

	err := handleGetOptions()
	if err != nil {
		t.Fatalf("handleGetOptions() unexpected error: %v", err)
	}

	want := []ResponseMessage{{Response: "NF"}}
	if !reflect.DeepEqual(sent, want) {
		t.Fatalf("sent = %#v, want %#v", sent, want)
	}
}

func TestHandleGetOptions_ReadsFile(t *testing.T) {
	origSend := sendMessageFn
	origStat := statFn
	origReadFile := readFileFn
	origGetenv := getenvFn
	origBaseDir := getBaseDirFn
	defer func() {
		sendMessageFn = origSend
		statFn = origStat
		readFileFn = origReadFile
		getenvFn = origGetenv
		getBaseDirFn = origBaseDir
	}()

	var sent []ResponseMessage

	sendMessageFn = func(content interface{}) {
		msg, ok := content.(ResponseMessage)
		if !ok {
			t.Fatalf("unexpected type sent: %T", content)
		}
		sent = append(sent, msg)
	}

	getenvFn = func(key string) string { return "" }
	getBaseDirFn = func() (string, error) { return `C:\X`, nil }
	statFn = func(name string) (fs.FileInfo, error) {
		return fakeFileInfo{name: "options.json"}, nil
	}
	readFileFn = func(name string) ([]byte, error) {
		return []byte("\n  hello  \n"), nil
	}

	err := handleGetOptions()
	if err != nil {
		t.Fatalf("handleGetOptions() unexpected error: %v", err)
	}

	want := []ResponseMessage{{Response: "hello"}}
	if !reflect.DeepEqual(sent, want) {
		t.Fatalf("sent = %#v, want %#v", sent, want)
	}
}

func TestHandleOpenPath_OK(t *testing.T) {
	origSend := sendMessageFn
	origStat := statFn
	origOpen := openInExplorerFn
	defer func() {
		sendMessageFn = origSend
		statFn = origStat
		openInExplorerFn = origOpen
	}()

	var sent []ResponseMessage
	var openedPath string
	var openedSelect bool

	sendMessageFn = func(content interface{}) {
		msg, ok := content.(ResponseMessage)
		if !ok {
			t.Fatalf("unexpected type sent: %T", content)
		}
		sent = append(sent, msg)
	}

	statFn = func(name string) (fs.FileInfo, error) {
		return fakeFileInfo{name: filepath.Base(name)}, nil
	}

	openInExplorerFn = func(path string, selectItem bool) error {
		openedPath = path
		openedSelect = selectItem
		return nil
	}

	msg := map[string]interface{}{
		"request": "P",
		"opt":     float64(1),
		"path":    "file:///C:/Temp/test.txt",
	}

	err := handleOpenPath(msg)
	if err != nil {
		t.Fatalf("handleOpenPath() unexpected error: %v", err)
	}

	if openedPath != `C:\Temp\test.txt` {
		t.Fatalf("openedPath = %q, want %q", openedPath, `C:\Temp\test.txt`)
	}

	if !openedSelect {
		t.Fatalf("openedSelect = false, want true")
	}

	want := []ResponseMessage{{Response: "OK"}}
	if !reflect.DeepEqual(sent, want) {
		t.Fatalf("sent = %#v, want %#v", sent, want)
	}
}

func TestHandleOpenPath_NotFound(t *testing.T) {
	origSend := sendMessageFn
	origStat := statFn
	origOpen := openInExplorerFn
	defer func() {
		sendMessageFn = origSend
		statFn = origStat
		openInExplorerFn = origOpen
	}()

	var sent []ResponseMessage

	sendMessageFn = func(content interface{}) {
		msg, ok := content.(ResponseMessage)
		if !ok {
			t.Fatalf("unexpected type sent: %T", content)
		}
		sent = append(sent, msg)
	}

	statFn = func(name string) (fs.FileInfo, error) {
		return nil, os.ErrNotExist
	}

	openInExplorerFn = func(path string, selectItem bool) error {
		t.Fatal("openInExplorerFn should not be called when file does not exist")
		return nil
	}

	msg := map[string]interface{}{
		"request": "P",
		"opt":     float64(0),
		"path":    "file:///C:/Temp/missing.txt",
	}

	err := handleOpenPath(msg)
	if err != nil {
		t.Fatalf("handleOpenPath() unexpected error: %v", err)
	}

	want := []ResponseMessage{{Response: "NF"}}
	if !reflect.DeepEqual(sent, want) {
		t.Fatalf("sent = %#v, want %#v", sent, want)
	}
}

func TestHandleOpenPath_InvalidOpt(t *testing.T) {
	msg := map[string]interface{}{
		"request": "P",
		"opt":     "abc",
		"path":    "file:///C:/Temp/test.txt",
	}

	err := handleOpenPath(msg)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestHandleOpenPath_OpenExplorerError(t *testing.T) {
	origSend := sendMessageFn
	origStat := statFn
	origOpen := openInExplorerFn
	defer func() {
		sendMessageFn = origSend
		statFn = origStat
		openInExplorerFn = origOpen
	}()

	sendMessageFn = func(content interface{}) {}

	statFn = func(name string) (fs.FileInfo, error) {
		return fakeFileInfo{name: filepath.Base(name)}, nil
	}

	openInExplorerFn = func(path string, selectItem bool) error {
		return errors.New("boom")
	}

	msg := map[string]interface{}{
		"request": "P",
		"opt":     float64(1),
		"path":    "file:///C:/Temp/test.txt",
	}

	err := handleOpenPath(msg)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestHandleGetVersion(t *testing.T) {
	origSend := sendMessageFn
	defer func() {
		sendMessageFn = origSend
	}()

	var sent []ResponseMessage

	sendMessageFn = func(content interface{}) {
		msg, ok := content.(ResponseMessage)
		if !ok {
			t.Fatalf("unexpected type sent: %T", content)
		}
		sent = append(sent, msg)
	}

	handleGetVersion()

	want := []ResponseMessage{{Response: Version}}
	if !reflect.DeepEqual(sent, want) {
		t.Fatalf("sent = %#v, want %#v", sent, want)
	}
}

func TestDispatch_O(t *testing.T) {
	called := false

	origSend := sendMessageFn
	origStat := statFn
	origReadFile := readFileFn
	origGetenv := getenvFn
	origBaseDir := getBaseDirFn
	defer func() {
		sendMessageFn = origSend
		statFn = origStat
		readFileFn = origReadFile
		getenvFn = origGetenv
		getBaseDirFn = origBaseDir
	}()

	sendMessageFn = func(content interface{}) {
		called = true
	}

	getenvFn = func(key string) string { return `options.json` }
	statFn = func(name string) (fs.FileInfo, error) {
		return fakeFileInfo{name: "options.json"}, nil
	}
	readFileFn = func(name string) ([]byte, error) {
		return []byte("abc"), nil
	}

	err := dispatch(map[string]interface{}{"request": "O"})
	if err != nil {
		t.Fatalf("dispatch() unexpected error: %v", err)
	}

	if !called {
		t.Fatal("expected sendMessageFn to be called")
	}
}

func TestDispatch_P(t *testing.T) {
	origSend := sendMessageFn
	origStat := statFn
	origOpen := openInExplorerFn
	defer func() {
		sendMessageFn = origSend
		statFn = origStat
		openInExplorerFn = origOpen
	}()

	var sent []ResponseMessage

	sendMessageFn = func(content interface{}) {
		msg, ok := content.(ResponseMessage)
		if !ok {
			t.Fatalf("unexpected type sent: %T", content)
		}
		sent = append(sent, msg)
	}

	statFn = func(name string) (fs.FileInfo, error) {
		return fakeFileInfo{name: filepath.Base(name)}, nil
	}

	openInExplorerFn = func(path string, selectItem bool) error {
		return nil
	}

	err := dispatch(map[string]interface{}{
		"request": "P",
		"opt":     float64(0),
		"path":    "file:///C:/Temp/test.txt",
	})
	if err != nil {
		t.Fatalf("dispatch() unexpected error: %v", err)
	}

	want := []ResponseMessage{{Response: "OK"}}
	if !reflect.DeepEqual(sent, want) {
		t.Fatalf("sent = %#v, want %#v", sent, want)
	}
}

func TestDispatch_V(t *testing.T) {
	origSend := sendMessageFn
	defer func() {
		sendMessageFn = origSend
	}()

	var sent []ResponseMessage

	sendMessageFn = func(content interface{}) {
		msg, ok := content.(ResponseMessage)
		if !ok {
			t.Fatalf("unexpected type sent: %T", content)
		}
		sent = append(sent, msg)
	}

	err := dispatch(map[string]interface{}{"request": "V"})
	if err != nil {
		t.Fatalf("dispatch() unexpected error: %v", err)
	}

	want := []ResponseMessage{{Response: Version}}
	if !reflect.DeepEqual(sent, want) {
		t.Fatalf("sent = %#v, want %#v", sent, want)
	}
}

func TestDispatch_UR(t *testing.T) {
	origSend := sendMessageFn
	defer func() {
		sendMessageFn = origSend
	}()

	var sent []ResponseMessage

	sendMessageFn = func(content interface{}) {
		msg, ok := content.(ResponseMessage)
		if !ok {
			t.Fatalf("unexpected type sent: %T", content)
		}
		sent = append(sent, msg)
	}

	err := dispatch(map[string]interface{}{"request": "X"})
	if err != nil {
		t.Fatalf("dispatch() unexpected error: %v", err)
	}

	want := []ResponseMessage{{Response: "UR"}}
	if !reflect.DeepEqual(sent, want) {
		t.Fatalf("sent = %#v, want %#v", sent, want)
	}
}

func TestDispatch_InvalidMessage(t *testing.T) {
	tests := []struct {
		name string
		msg  map[string]interface{}
	}{
		{"missing request", map[string]interface{}{}},
		{"empty request", map[string]interface{}{"request": ""}},
		{"wrong type request", map[string]interface{}{"request": 123}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := dispatch(tt.msg)
			if err == nil {
				t.Fatal("expected error, got nil")
			}
		})
	}
}

func TestSendError(t *testing.T) {
	origSend := sendMessageFn
	defer func() {
		sendMessageFn = origSend
	}()

	var got ResponseMessage

	sendMessageFn = func(content interface{}) {
		msg, ok := content.(ResponseMessage)
		if !ok {
			t.Fatalf("unexpected type sent: %T", content)
		}
		got = msg
	}

	sendError("BI", "bad input")

	want := ResponseMessage{
		Response: "BI",
		Error:    "bad input",
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got = %#v, want %#v", got, want)
	}
}

type fakeFileInfo struct {
	name string
}

func (f fakeFileInfo) Name() string       { return f.name }
func (f fakeFileInfo) Size() int64        { return 0 }
func (f fakeFileInfo) Mode() fs.FileMode  { return 0 }
func (f fakeFileInfo) ModTime() time.Time { return time.Time{} }
func (f fakeFileInfo) IsDir() bool        { return false }
func (f fakeFileInfo) Sys() interface{}   { return nil }