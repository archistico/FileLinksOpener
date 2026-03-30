package main

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const Version = "0.1"

type RequestMessage struct {
	Request string      `json:"request"`
	Opt     interface{} `json:"opt,omitempty"`
	Path    interface{} `json:"path,omitempty"`
}

type ResponseMessage struct {
	Response string `json:"response"`
	Error    string `json:"error,omitempty"`
}

type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string {
	return e.Message
}

var (
	sendMessageFn    = sendMessage
	openInExplorerFn = openInExplorer
	statFn           = os.Stat
	readFileFn       = os.ReadFile
	getenvFn         = os.Getenv
	getBaseDirFn     = getBaseDir
)

func main() {
	msg, err := getMessage()
	if err != nil {
		sendError("BI", err.Error())
		return
	}

	if err := dispatch(msg); err != nil {
		var ve *ValidationError
		if errors.As(err, &ve) {
			sendError("BI", err.Error())
			return
		}
		sendError("EX", err.Error())
	}
}

func readExactly(f *os.File, size uint32) ([]byte, error) {
	buf := make([]byte, size)
	var total uint32 = 0

	for total < size {
		n, err := f.Read(buf[total:])
		if err != nil {
			return nil, err
		}
		if n == 0 {
			break
		}
		total += uint32(n)
	}

	if total != size {
		return nil, fmt.Errorf("payload Native Messaging incompleto")
	}

	return buf, nil
}

func getMessage() (map[string]interface{}, error) {
	header := make([]byte, 4)

	n, err := os.Stdin.Read(header)
	if err != nil {
		return nil, err
	}
	if n == 0 {
		os.Exit(0)
	}
	if n != 4 {
		return nil, &ValidationError{Message: "header Native Messaging incompleto"}
	}

	length := binary.LittleEndian.Uint32(header)
	if length == 0 {
		return nil, &ValidationError{Message: "lunghezza messaggio non valida"}
	}

	payload, err := readExactly(os.Stdin, length)
	if err != nil {
		return nil, &ValidationError{Message: err.Error()}
	}

	var msg map[string]interface{}
	if err := json.Unmarshal(payload, &msg); err != nil {
		return nil, &ValidationError{Message: "payload JSON non valido"}
	}

	return msg, nil
}

func sendMessage(content interface{}) {
	raw, err := json.Marshal(content)
	if err != nil {
		fallback := []byte(`{"response":"EX","error":"errore serializzazione risposta"}`)
		header := make([]byte, 4)
		binary.LittleEndian.PutUint32(header, uint32(len(fallback)))
		_, _ = os.Stdout.Write(header)
		_, _ = os.Stdout.Write(fallback)
		_ = os.Stdout.Sync()
		return
	}

	header := make([]byte, 4)
	binary.LittleEndian.PutUint32(header, uint32(len(raw)))

	_, _ = os.Stdout.Write(header)
	_, _ = os.Stdout.Write(raw)
	_ = os.Stdout.Sync()
}

func sendError(code, message string) {
	sendMessageFn(ResponseMessage{
		Response: code,
		Error:    message,
	})
}

func dispatch(msg map[string]interface{}) error {
	reqRaw, ok := msg["request"]
	if !ok {
		return &ValidationError{Message: "campo 'request' mancante o non valido"}
	}

	req, ok := reqRaw.(string)
	if !ok || strings.TrimSpace(req) == "" {
		return &ValidationError{Message: "campo 'request' mancante o non valido"}
	}

	switch req {
	case "O":
		return handleGetOptions()
	case "P":
		return handleOpenPath(msg)
	case "V":
		handleGetVersion()
		return nil
	default:
		sendMessageFn(ResponseMessage{Response: "UR"})
		return nil
	}
}

func getBaseDir() (string, error) {
	exePath, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.Dir(exePath), nil
}

func getOptionsFilePath() (string, error) {
	if env := strings.TrimSpace(getenvFn("FLO_OPTIONS_FILE")); env != "" {
		return env, nil
	}

	baseDir, err := getBaseDirFn()
	if err != nil {
		return "", err
	}

	return filepath.Join(baseDir, "options.json"), nil
}

func cleanOptionsText(text string) string {
	return strings.TrimSpace(text)
}

func handleGetOptions() error {
	optionsPath, err := getOptionsFilePath()
	if err != nil {
		return fmt.Errorf("errore nel determinare il path di options.json: %w", err)
	}

	_, err = statFn(optionsPath)
	if err != nil {
		if os.IsNotExist(err) {
			sendMessageFn(ResponseMessage{Response: "NF"})
			return nil
		}
		return fmt.Errorf("errore nel controllo di options.json: %w", err)
	}

	data, err := readFileFn(optionsPath)
	if err != nil {
		return fmt.Errorf("errore durante la lettura di options.json: %w", err)
	}

	sendMessageFn(ResponseMessage{
		Response: cleanOptionsText(string(data)),
	})

	return nil
}

func validateOpt(value interface{}) (int, error) {
	switch v := value.(type) {
	case nil:
		return 0, nil
	case float64:
		if v != float64(int(v)) {
			return 0, &ValidationError{Message: "il campo 'opt' deve essere un numero intero"}
		}
		return int(v), nil
	case string:
		v = strings.TrimSpace(v)
		if v == "" {
			return 0, nil
		}
		var parsed int
		n, err := fmt.Sscanf(v, "%d", &parsed)
		if err != nil || n != 1 {
			return 0, &ValidationError{Message: "il campo 'opt' deve essere un numero intero"}
		}
		return parsed, nil
	default:
		return 0, &ValidationError{Message: "il campo 'opt' deve essere un numero intero"}
	}
}

func fileURIToWindowsPath(raw interface{}) (string, error) {
	rawStr, ok := raw.(string)
	if !ok || strings.TrimSpace(rawStr) == "" {
		return "", &ValidationError{Message: "il campo 'path' deve essere una stringa non vuota"}
	}

	u, err := url.Parse(rawStr)
	if err != nil {
		return "", &ValidationError{Message: "il campo 'path' non è un URI valido"}
	}

	if !strings.EqualFold(u.Scheme, "file") {
		return "", &ValidationError{Message: "il campo 'path' deve essere un URI con schema file://"}
	}

	var windowsPath string

	if u.Host != "" {
		// UNC path: file://server/share/folder/file.txt
		windowsPath = `\\` + u.Host + strings.ReplaceAll(u.Path, "/", `\`)
	} else {
		// Local path: file:///C:/Temp/test.txt
		windowsPath = strings.ReplaceAll(u.Path, "/", `\`)
	}

	unescaped, err := url.PathUnescape(windowsPath)
	if err != nil {
		return "", &ValidationError{Message: "impossibile decodificare il campo 'path'"}
	}

	// Caso locale tipico:
	// \C:\Temp\file.txt  -> C:\Temp\file.txt
	// /C:/Temp/file.txt  -> C:\Temp\file.txt (già convertito sopra)
	if len(unescaped) >= 3 && (unescaped[0] == '\\') && isWindowsDrivePath(unescaped[1:]) {
		unescaped = unescaped[1:]
	}

	unescaped = filepath.Clean(unescaped)
	return unescaped, nil
}

func openInExplorer(path string, selectItem bool) error {
	var cmd *exec.Cmd

	if selectItem {
		cmd = exec.Command("explorer.exe", "/select,", path)
	} else {
		cmd = exec.Command("explorer.exe", path)
	}

	return cmd.Start()
}

func handleOpenPath(msg map[string]interface{}) error {
	opt, err := validateOpt(msg["opt"])
	if err != nil {
		return err
	}

	path, err := fileURIToWindowsPath(msg["path"])
	if err != nil {
		return err
	}

	_, err = statFn(path)
	if err != nil {
		if os.IsNotExist(err) {
			sendMessageFn(ResponseMessage{Response: "NF"})
			return nil
		}
		return fmt.Errorf("errore durante il controllo del path: %w", err)
	}

	selectItem := (opt & 0x01) != 0

	if err := openInExplorerFn(path, selectItem); err != nil {
		return fmt.Errorf("errore durante l'apertura del path: %w", err)
	}

	sendMessageFn(ResponseMessage{Response: "OK"})
	return nil
}

func handleGetVersion() {
	sendMessageFn(ResponseMessage{
		Response: Version,
	})
}

func isWindowsDrivePath(s string) bool {
	if len(s) < 3 {
		return false
	}

	drive := s[0]
	if !((drive >= 'A' && drive <= 'Z') || (drive >= 'a' && drive <= 'z')) {
		return false
	}

	return s[1] == ':' && (s[2] == '\\' || s[2] == '/')
}