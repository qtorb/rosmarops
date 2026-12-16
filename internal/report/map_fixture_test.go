package report

import (
	"strconv"
	"testing"
)

// mapFixture is a full map: nine agents (six drawn), thirteen services
// outside (ten drawn), six folders (four drawn) and one with eleven files,
// lines of every colour, findings on lines and on elements, and a home with
// a type of fifteen devices (twelve drawn), with warnings.
func mapFixture(t *testing.T, groups, outside int, homeOn bool) mapModel {
	t.Helper()
	b := newMapBuilder(mapCtx(t, nil))
	sevs := []string{mapRed, mapAmb, mapOK}
	for i := 0; i < 9; i++ {
		b.agent("a" + strconv.Itoa(i)).Label = "Agent number " + strconv.Itoa(i)
	}
	var svcs []string
	for i := 0; i < outside; i++ {
		cat := ""
		if i%5 == 4 {
			cat = "home"
		}
		svcs = append(svcs, b.service("Service with a long name "+strconv.Itoa(i), cat))
	}
	var files []string
	for gi := 0; gi < groups; gi++ {
		gid := "g-" + strconv.Itoa(gi)
		b.groups[gid] = &mapGroup{ID: gid, Label: "~/projects/a-project-with-a-long-folder-name-" + strconv.Itoa(gi)}
		n := 2
		if gi == 0 {
			n = 11
		}
		for k := 0; k < n; k++ {
			id := "f" + strconv.Itoa(gi) + "-" + strconv.Itoa(k)
			kind := mapFile
			if k%3 == 1 {
				kind = mapKey
			}
			b.elems[id] = &mapNode{ID: id, Label: "file-" + strconv.Itoa(gi) + "-" + strconv.Itoa(k) + ".json", Kind: kind}
			b.group[id] = gid
			files = append(files, id)
		}
	}
	fn := 0
	finding := func(from, to, sev string) string {
		fn++
		id := "fd" + strconv.Itoa(fn)
		b.findings[id] = mapFinding{Sev: sev, Title: "Finding " + strconv.Itoa(fn), From: from, To: to}
		return id
	}
	for i := 0; i < 9; i++ {
		a := "a" + strconv.Itoa(i)
		for j, s := range svcs {
			if (i+j)%4 == 0 {
				sev := sevs[(i+j)%3]
				f := ""
				if sev != mapOK {
					f = finding(a, s, sev)
				}
				b.line(a, s, sev, f, "uses it")
			}
		}
		for j, f := range files {
			if (i*3+j)%7 == 0 {
				sev := sevs[(i+j)%2]
				b.line(a, f, sev, finding(a, f, sev), "")
			}
		}
	}
	// Findings on an element alone, with no line.
	if len(files) > 0 {
		b.elems[files[0]].Findings = append(b.elems[files[0]].Findings, finding("", files[0], mapRed))
	}
	b.agents["a1"].Findings = append(b.agents["a1"].Findings, finding("a1", "", mapAmb))
	m := b.model()
	m.Home = &mapHomeView{Findings: map[string]mapFinding{}, Text: map[string]string{"home.more": "+{n} more"}, Types: []mapGroup{}}
	if homeOn {
		m.Home.On = true
		for ti, kind := range []string{"router", "computer", "tv", "speaker"} {
			g := mapGroup{ID: kind, Label: "Type " + kind}
			n := []int{1, 15, 3, 2}[ti]
			for k := 0; k < n; k++ {
				id := "home-d" + kind + strconv.Itoa(k)
				d := mapNode{ID: id, Label: "Device " + strconv.Itoa(k), Kind: kind, Sev: sevs[(k+ti)%3], Kicker: kind, Home: &mapDevice{Address: "192.168.1." + strconv.Itoa(k), Signals: []string{"a sign"}, Unknown: []string{"unknown"}}}
				if k%4 == 3 {
					fid := "home-f-" + id
					m.Home.Findings[fid] = mapFinding{Sev: mapAmb, Title: "Warning", From: id}
					d.Findings = []string{fid}
				}
				g.Items = append(g.Items, d)
			}
			m.Home.Types = append(m.Home.Types, g)
		}
	}
	m.finish(func(n int) string { return "+" + strconv.Itoa(n) + " more" })
	return m
}
