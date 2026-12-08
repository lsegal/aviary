package projects
import ("testing";"context";"strings";"github.com/lsegal/aviary/internal/projects/core")
func TestZZLive(t *testing.T){ m:=readTestManager(t,&fakeGH{}); m.ghRunCommand=nil
m.snapshot.Store(&core.Snapshot{Targets:[]string{"lsegal/aviary"}})
r,err:=m.GitHubRead(context.Background(),"lsegal/aviary","actions/jobs/147057652047/logs","","")
if err!=nil{t.Fatal(err)}; s:=r["text"].(string); t.Log(len(s),strings.Contains(s,"\x1b"),s[len(s)-300:])}
