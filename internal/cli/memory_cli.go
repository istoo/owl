package cli

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/istoo/owl/internal/memory"
)

const memoryUsage = `usage: owl memory [list|search|add|get|forget|prune|stats]

  owl memory [list] [--scope <global|project|agent:id>] [--kind <kind>] [--status <active|candidate|archived|superseded|all>] [--tag <tag>] [--limit N] [--json]
                                  list shared memories (active by default; --scope project uses the current folder)
  owl memory search <words…> [--scope <scope>] [--kind <kind>] [--tag <tag>] [--status <status>] [--limit N] [--json]
                                  search memories by words (and meaning when enabled)
  owl memory add <text…> [--kind <kind>] [--scope <global|project|agent:id>] [--tag <a,b>] [--why <reason>] [--pin] [--json]
                                  save a memory (kinds: profile, preference, rule, reference, fact, procedure, episode)
  owl memory get <id> [--json]    show one memory in full
  owl memory forget <id>… [--hard] [--json]
                                  archive one or more memories (--hard removes them for good)
  owl memory prune [--json]       apply retention now (archive stale candidates, remove old archived memories)
  owl memory stats [--json]       count memories by status, kind and scope
`

func memoryCmd(args []string) error {
	if len(args) == 0 {
		return memoryListCmd(nil)
	}
	sub := args[0]
	rest := args[1:]
	if strings.HasPrefix(sub, "-") {
		return memoryListCmd(args)
	}
	switch sub {
	case "list", "ls":
		return memoryListCmd(rest)
	case "search", "find":
		return memorySearchCmd(rest)
	case "add", "save":
		return memoryAddCmd(rest)
	case "get", "show":
		return memoryGetCmd(rest)
	case "forget", "rm", "remove", "delete":
		return memoryForgetCmd(rest)
	case "prune":
		return memoryPruneCmd(rest)
	case "stats", "stat":
		return memoryStatsCmd(rest)
	default:
		return fmt.Errorf("unknown memory subcommand %q\n\n%s", sub, strings.TrimRight(memoryUsage, "\n"))
	}
}

func resolveMemoryScope(raw string) (scope string, proj *memory.Project, err error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "all" {
		return "", nil, nil
	}
	if raw == "project" || raw == "." {
		cwd, err := os.Getwd()
		if err != nil {
			return "", nil, err
		}
		p := memory.ProjectOf(cwd)
		if p == nil {
			return "", nil, errors.New("could not determine a project scope for the current folder")
		}
		return memory.ScopeOf(p), p, nil
	}
	return raw, nil, nil
}

func memoryListCmd(args []string) error {
	var scopeRaw, kind, status, tag string
	var limit int
	var asJSON bool
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--json":
			asJSON = true
		case "--scope":
			if i+1 >= len(args) {
				return errors.New("--scope needs a value")
			}
			i++
			scopeRaw = args[i]
		case "--kind":
			if i+1 >= len(args) {
				return errors.New("--kind needs a value")
			}
			i++
			kind = args[i]
		case "--status":
			if i+1 >= len(args) {
				return errors.New("--status needs a value")
			}
			i++
			status = args[i]
		case "--tag":
			if i+1 >= len(args) {
				return errors.New("--tag needs a value")
			}
			i++
			tag = args[i]
		case "--limit", "-n":
			if i+1 >= len(args) {
				return errors.New("--limit needs a number")
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil || n < 0 {
				return fmt.Errorf("invalid --limit %q", args[i])
			}
			limit = n
		default:
			return fmt.Errorf("unknown argument %q\n\n%s", args[i], strings.TrimRight(memoryUsage, "\n"))
		}
	}

	scope, _, err := resolveMemoryScope(scopeRaw)
	if err != nil {
		return err
	}
	if status == "" {
		status = memory.Active
	}

	all, _, err := memory.All()
	if err != nil {
		return err
	}
	var out []*memory.Memory
	for _, m := range all {
		if status != "all" && m.Status != status {
			continue
		}
		if scope != "" && m.Scope != scope {
			continue
		}
		if kind != "" && m.Kind != kind {
			continue
		}
		if tag != "" && !slices.Contains(m.Tags, strings.ToLower(strings.TrimSpace(tag))) {
			continue
		}
		out = append(out, m)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	if asJSON {
		if out == nil {
			out = []*memory.Memory{}
		}
		return printJSON(out)
	}
	if len(out) == 0 {
		fmt.Println(muted.Render("No memories found."))
		return nil
	}
	for _, m := range out {
		printMemoryRow(m, 0)
	}
	return nil
}

func memorySearchCmd(args []string) error {
	var scopeRaw, kind, status, tag string
	var limit int
	var asJSON bool
	var words []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--json":
			asJSON = true
		case "--scope":
			if i+1 >= len(args) {
				return errors.New("--scope needs a value")
			}
			i++
			scopeRaw = args[i]
		case "--kind":
			if i+1 >= len(args) {
				return errors.New("--kind needs a value")
			}
			i++
			kind = args[i]
		case "--status":
			if i+1 >= len(args) {
				return errors.New("--status needs a value")
			}
			i++
			status = args[i]
		case "--tag":
			if i+1 >= len(args) {
				return errors.New("--tag needs a value")
			}
			i++
			tag = args[i]
		case "--limit", "-n":
			if i+1 >= len(args) {
				return errors.New("--limit needs a number")
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil || n < 0 {
				return fmt.Errorf("invalid --limit %q", args[i])
			}
			limit = n
		default:
			if strings.HasPrefix(args[i], "-") {
				return fmt.Errorf("unknown flag %q\n\n%s", args[i], strings.TrimRight(memoryUsage, "\n"))
			}
			words = append(words, args[i])
		}
	}
	qText := strings.TrimSpace(strings.Join(words, " "))
	if qText == "" {
		return errors.New("search needs words to look for: owl memory search <words…>")
	}
	scope, _, err := resolveMemoryScope(scopeRaw)
	if err != nil {
		return err
	}
	q := memory.Query{
		Text:   qText,
		Status: status,
		Limit:  limit,
	}
	if scope != "" {
		q.Scopes = []string{scope}
	}
	if kind != "" {
		q.Kinds = []string{kind}
	}
	if tag != "" {
		q.Tags = memory.CleanTags(strings.Split(tag, ","))
	}
	hits, err := memory.Search(q)
	if err != nil {
		return err
	}
	if asJSON {
		if hits == nil {
			hits = []memory.Hit{}
		}
		return printJSON(hits)
	}
	if len(hits) == 0 {
		fmt.Println(muted.Render("No matching memories."))
		return nil
	}
	for _, h := range hits {
		printMemoryRow(h.Memory, h.Score)
	}
	return nil
}

func memoryAddCmd(args []string) error {
	kind := memory.Fact
	scopeRaw := memory.Global
	var why string
	var tags []string
	var pinned, asJSON bool
	var words []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--json":
			asJSON = true
		case "--pin":
			pinned = true
		case "--kind":
			if i+1 >= len(args) {
				return errors.New("--kind needs a value")
			}
			i++
			kind = args[i]
		case "--scope":
			if i+1 >= len(args) {
				return errors.New("--scope needs a value")
			}
			i++
			scopeRaw = args[i]
		case "--why":
			if i+1 >= len(args) {
				return errors.New("--why needs a value")
			}
			i++
			why = args[i]
		case "--tag", "--tags":
			if i+1 >= len(args) {
				return errors.New("--tag needs a value")
			}
			i++
			tags = append(tags, strings.Split(args[i], ",")...)
		default:
			if strings.HasPrefix(args[i], "-") {
				return fmt.Errorf("unknown flag %q\n\n%s", args[i], strings.TrimRight(memoryUsage, "\n"))
			}
			words = append(words, args[i])
		}
	}
	text := strings.TrimSpace(strings.Join(words, " "))
	if text == "" {
		return errors.New("add needs text: owl memory add <text…>")
	}
	scope, proj, err := resolveMemoryScope(scopeRaw)
	if err != nil {
		return err
	}
	if scope == "" {
		scope = memory.Global
	}
	in := memory.Input{
		Text:   &text,
		Kind:   &kind,
		Scope:  &scope,
		Pinned: &pinned,
	}
	if why != "" {
		in.Why = &why
	}
	if len(tags) > 0 {
		cleaned := memory.CleanTags(tags)
		in.Tags = &cleaned
	}
	m, added, err := memory.Save(in, memory.FromUser, nil, proj)
	if err != nil {
		return err
	}
	if asJSON {
		return printJSON(map[string]any{"memory": m, "added": added})
	}
	verb := "updated"
	if added {
		verb = "saved"
	}
	fmt.Printf("%s %s %s %s\n", green.Render("✓"), bold.Render(m.ID), muted.Render("("+verb+")"), m.Text)
	return nil
}

func memoryGetCmd(args []string) error {
	var id string
	var asJSON bool
	for _, a := range args {
		if a == "--json" {
			asJSON = true
			continue
		}
		if strings.HasPrefix(a, "-") {
			return fmt.Errorf("unknown flag %q", a)
		}
		if id == "" {
			id = a
		} else {
			return errors.New("get takes one memory id")
		}
	}
	if id == "" {
		return errors.New("get needs a memory id: owl memory get <id>")
	}
	m, err := memory.Get(id)
	if err != nil {
		return err
	}
	if asJSON {
		return printJSON(m)
	}
	fmt.Printf("%s  %s  %s  %s\n", bold.Render(m.ID), m.Kind, m.Scope, muted.Render(m.Status))
	fmt.Println(m.Text)
	if m.Why != "" {
		fmt.Println(muted.Render("why: ") + m.Why)
	}
	if len(m.Tags) > 0 {
		fmt.Println(muted.Render("tags: ") + strings.Join(m.Tags, ", "))
	}
	if m.Pinned {
		fmt.Println(muted.Render("pinned: ") + "yes")
	}
	fmt.Printf("%s %s  %s %s  %s %d\n",
		muted.Render("origin:"), m.Origin,
		muted.Render("updated:"), m.Updated.Local().Format("2006-01-02 15:04"),
		muted.Render("uses:"), m.Uses)
	return nil
}

func memoryForgetCmd(args []string) error {
	var ids []string
	var hard, asJSON bool
	for _, a := range args {
		switch a {
		case "--hard":
			hard = true
		case "--json":
			asJSON = true
		default:
			if strings.HasPrefix(a, "-") {
				return fmt.Errorf("unknown flag %q", a)
			}
			ids = append(ids, a)
		}
	}
	if len(ids) == 0 {
		return errors.New("forget needs at least one memory id: owl memory forget <id>…")
	}
	if hard {
		if err := memory.Remove(ids...); err != nil {
			return err
		}
		if asJSON {
			return printJSON(map[string]any{"removed": ids})
		}
		fmt.Printf("%s removed %d %s\n", green.Render("✓"), len(ids), memoryNoun(len(ids)))
		return nil
	}
	var archived []*memory.Memory
	for _, id := range ids {
		m, err := memory.Forget(id)
		if err != nil {
			return err
		}
		archived = append(archived, m)
	}
	if asJSON {
		return printJSON(map[string]any{"archived": archived})
	}
	fmt.Printf("%s archived %d %s\n", green.Render("✓"), len(archived), memoryNoun(len(archived)))
	return nil
}

func memoryPruneCmd(args []string) error {
	asJSON := false
	for _, a := range args {
		if a == "--json" {
			asJSON = true
			continue
		}
		return fmt.Errorf("unknown flag %q", a)
	}
	res, err := memory.Prune()
	if err != nil {
		return err
	}
	if asJSON {
		return printJSON(map[string]int{"archived": res.Archived, "removed": res.Removed})
	}
	if res.Archived == 0 && res.Removed == 0 {
		fmt.Println(muted.Render("Nothing due for pruning."))
		return nil
	}
	fmt.Printf("%s archived %d, removed %d\n", green.Render("✓"), res.Archived, res.Removed)
	return nil
}

func memoryStatsCmd(args []string) error {
	asJSON := false
	for _, a := range args {
		if a == "--json" {
			asJSON = true
			continue
		}
		return fmt.Errorf("unknown flag %q", a)
	}
	all, projects, err := memory.All()
	if err != nil {
		return err
	}
	byStatus := map[string]int{}
	byKind := map[string]int{}
	byScope := map[string]int{}
	pinned := 0
	for _, m := range all {
		byStatus[m.Status]++
		byKind[m.Kind]++
		scopeBucket := m.Scope
		if strings.HasPrefix(scopeBucket, "project:") {
			scopeBucket = "project"
		} else if strings.HasPrefix(scopeBucket, "agent:") {
			scopeBucket = "agent"
		}
		byScope[scopeBucket]++
		if m.Pinned {
			pinned++
		}
	}
	if asJSON {
		return printJSON(map[string]any{
			"total":    len(all),
			"pinned":   pinned,
			"projects": len(projects),
			"dir":      memory.Dir(),
			"status":   byStatus,
			"kind":     byKind,
			"scope":    byScope,
		})
	}
	fmt.Printf("%s %d (%d pinned, %d projects)\n", bold.Render("Memories:"), len(all), pinned, len(projects))
	fmt.Printf("  %s %s\n", muted.Render("folder:"), memory.Dir())
	if len(byStatus) > 0 {
		fmt.Printf("  %s %s\n", muted.Render("status:"), formatCounts(byStatus))
	}
	if len(byKind) > 0 {
		fmt.Printf("  %s %s\n", muted.Render("kind:  "), formatCounts(byKind))
	}
	if len(byScope) > 0 {
		fmt.Printf("  %s %s\n", muted.Render("scope: "), formatCounts(byScope))
	}
	return nil
}

func printMemoryRow(m *memory.Memory, score float64) {
	pin := ""
	if m.Pinned {
		pin = " ★"
	}
	sc := ""
	if score > 0 {
		sc = fmt.Sprintf(" %.2f", score)
	}
	text := strings.Join(strings.Fields(m.Text), " ")
	tags := ""
	if len(m.Tags) > 0 {
		tags = " " + faint.Render("#"+strings.Join(m.Tags, " #"))
	}
	fmt.Printf("%s  %s  %s%s%s  %s%s\n",
		bold.Render(m.ID),
		muted.Render(fmt.Sprintf("%-10s", m.Kind)),
		faint.Render(m.Scope),
		pin,
		faint.Render(sc),
		text,
		tags,
	)
}

func formatCounts(m map[string]int) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = fmt.Sprintf("%s=%d", k, m[k])
	}
	return strings.Join(parts, "  ")
}

func memoryNoun(n int) string {
	if n == 1 {
		return "memory"
	}
	return "memories"
}
