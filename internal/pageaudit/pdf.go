package pageaudit

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
)

// PrintHTML prints a self-contained HTML document without navigating to a URL.
// An optional local sidecar keeps the browser and fonts out of the server process.
func PrintHTML(ctx context.Context, content string) ([]byte, error) {
	port := os.Getenv("CORE_SYSTEM_PDF_CHROME_PORT")
	if port == "" {
		b, err := Launch(ctx, LaunchOptions{Headless: true})
		if err != nil {
			return nil, err
		}
		defer b.Close()
		return b.printHTML(ctx, content)
	}
	if err := acquireChrome(ctx); err != nil {
		return nil, err
	}
	defer releaseChrome()
	conn, err := localPrintConn(ctx, port)
	if err != nil {
		return nil, err
	}
	defer conn.close()
	// The disposable context owns no application cookies and is automatically
	// destroyed on disconnect, including timeouts and client cancellations.
	var isolated struct{ BrowserContextID string }
	if err := conn.call(ctx, "", "Target.createBrowserContext", map[string]any{"disposeOnDetach": true}, &isolated); err != nil {
		return nil, err
	}
	var target struct{ TargetID string }
	if err := conn.call(ctx, "", "Target.createTarget", map[string]any{"url": "about:blank", "browserContextId": isolated.BrowserContextID}, &target); err != nil {
		return nil, err
	}
	var session struct{ SessionID string }
	if err := conn.call(ctx, "", "Target.attachToTarget", map[string]any{"targetId": target.TargetID, "flatten": true}, &session); err != nil {
		return nil, err
	}
	b := &Browser{conn: conn, session: session.SessionID}
	return b.printHTML(ctx, content)
}

func localPrintConn(ctx context.Context, port string) (*cdpConn, error) {
	n, err := strconv.ParseUint(port, 10, 16)
	if err != nil || n == 0 {
		return nil, fmt.Errorf("invalid PDF browser port")
	}
	host := "127.0.0.1:" + port
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+host+"/json/version", nil)
	if err != nil {
		return nil, err
	}
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var info struct{ WebSocketDebuggerURL string }
	if err := json.NewDecoder(res.Body).Decode(&info); err != nil {
		return nil, err
	}
	ws, err := url.Parse(info.WebSocketDebuggerURL)
	if err != nil || ws.Scheme != "ws" || ws.Host != host || !strings.HasPrefix(ws.Path, "/devtools/browser/") {
		return nil, fmt.Errorf("invalid local PDF browser endpoint")
	}
	return dialCDP(ctx, ws.String())
}

func (b *Browser) printHTML(ctx context.Context, content string) ([]byte, error) {
	call := func(method string, params map[string]any, out any) error {
		return b.conn.call(ctx, b.session, method, params, out)
	}
	if err := call("Network.enable", nil, nil); err != nil {
		return nil, err
	}
	if err := call("Network.setBlockedURLs", map[string]any{"urls": []string{"*"}}, nil); err != nil {
		return nil, err
	}
	var frames struct {
		FrameTree struct{ Frame struct{ ID string } }
	}
	if err := call("Page.getFrameTree", nil, &frames); err != nil {
		return nil, err
	}
	if err := call("Page.setDocumentContent", map[string]any{"frameId": frames.FrameTree.Frame.ID, "html": content}, nil); err != nil {
		return nil, err
	}
	if _, err := b.eval(ctx, "document.fonts.ready.then(() => true)"); err != nil {
		return nil, err
	}
	var result struct{ Data string }
	if err := call("Page.printToPDF", map[string]any{"printBackground": true, "preferCSSPageSize": true, "displayHeaderFooter": false, "generateTaggedPDF": true}, &result); err != nil {
		return nil, err
	}
	raw, err := base64Decode(result.Data)
	if err != nil || !bytes.HasPrefix(raw, []byte("%PDF-")) {
		return nil, fmt.Errorf("invalid PDF output")
	}
	return raw, nil
}
