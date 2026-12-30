package handler

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wrath-y/local-rag/internal/storygraph"
	"github.com/gin-gonic/gin"
)

func TestStoryRequestsAreStatelessAndStrict(t *testing.T) {
	h := new(Handler)
	r := gin.New()
	r.POST("/v1/graphs/:namespace/draft-context", h.DraftContext)
	r.POST("/v1/graphs/:namespace/story-policy", h.StoryPolicy)
	run := func(name, path, body string, ok bool) []byte {
		t.Helper()
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/v1/graphs/"+name+"/"+path, strings.NewReader(body)))
		if (w.Code == 200) != ok || !ok && (w.Code < 400 || w.Code >= 500 || strings.Contains(w.Body.String(), "秘密")) {
			t.Fatalf("%s code=%d body=%s", path, w.Code, w.Body.String())
		}
		return w.Body.Bytes()
	}
	for _, path := range []string{"draft-context", "story-policy"} {
		for _, bad := range []string{"", "null", "[]", `{"秘密":"秘密"}`, `{"characters":[],"characters":[]}`, `{}{}`} {
			run("a", path, bad, false)
		}
		run("..", path, "{}", false)
	}
	body := func(text string) string {
		return fmt.Sprintf(`{"query":"顾青","sources":[{"version":"first","number":1,"hash":"%x","text":%q}]}`, sha256.Sum256([]byte(text)), text)
	}
	for _, tc := range []struct {
		ns, text string
		n        int
	}{{"same", "顾青师承唐梨。", 1}, {"other", "拂晓了。", 0}, {"same", "拂晓了。", 0}} {
		raw := run(tc.ns, "draft-context", body(tc.text), true)
		var d storygraph.DraftResult
		if err := json.Unmarshal(raw, &d); err != nil || d.Namespace != tc.ns || len(d.Selected) != tc.n || len(d.Updates) != 1 || d.Updates[0].Text != "" || len(d.Updates[0].Links) != tc.n {
			t.Fatalf("%s %v", raw, err)
		}
	}
	bad := strings.Replace(body("秘密"), "秘密", "伪造秘密", 1)
	run("a", "draft-context", bad, false)
	raw := run("a", "story-policy", `{"characters":[{"canonical":"顾青","aliases":["阿青"]}],"claims":[{"id":"f","from":"唐梨","type":"救下","to":"顾青","quote":"顾青救下唐梨。"}]}`, true)
	var p storygraph.PublicationPolicy
	if err := json.Unmarshal(raw, &p); err != nil || p.Aliases["阿青"] != "顾青" || p.Cautions["f"] != "direction" {
		t.Fatal(err, string(raw))
	}
}
