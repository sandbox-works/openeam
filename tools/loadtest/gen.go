package main

import (
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
)

// Sources of the generated values: the file import and a second source with
// higher priority for some fields, so that conflicts occur.
const (
	srcFile    = "excel"
	srcMonitor = "monitoring"
	prioFile   = 50
	prioMon    = 80
	batchSize  = 5000 // elements or relations per transaction
)

// typeShare is the share of each type per 1000 elements, modelled on
// a mid-sized company (80 elements) plus 2 % business units with a hierarchy.
var typeShare = []struct {
	typ   string
	share int
}{
	{model.TypeStrategy, 50}, {model.TypeCapability, 160}, {model.TypeApplication, 255},
	{model.TypeITSystem, 125}, {model.TypeHardware, 60}, {model.TypeLocation, 75},
	{model.TypeDataObject, 170}, {model.TypeInitiative, 85}, {model.TypeBusinessUnit, 20},
}

// relShare is the mix of relation types per 137 relations,
// modelled on the same company
// (80 elements), plus 'depends on' between initiatives; from and to give
// the element types.
var relShare = []struct {
	rel, from, to string
	n             int
}{
	{model.RelAffects, model.TypeInitiative, model.TypeApplication, 15},
	{model.RelAffects, model.TypeInitiative, model.TypeITSystem, 6},
	{model.RelContributesTo, model.TypeCapability, model.TypeStrategy, 9},
	{model.RelExchangesDataWith, model.TypeApplication, model.TypeApplication, 18},
	{model.RelLocatedIn, model.TypeITSystem, model.TypeLocation, 5},
	{model.RelLocatedIn, model.TypeHardware, model.TypeLocation, 3},
	{model.RelPartOf, model.TypeCapability, model.TypeCapability, 2},
	{model.RelProcesses, model.TypeApplication, model.TypeDataObject, 24},
	{model.RelReplaces, model.TypeApplication, model.TypeApplication, 3},
	{model.RelRunsOn, model.TypeApplication, model.TypeITSystem, 12},
	{model.RelRunsOn, model.TypeITSystem, model.TypeHardware, 6},
	{model.RelServes, model.TypeInitiative, model.TypeStrategy, 9},
	{model.RelSupports, model.TypeApplication, model.TypeCapability, 25},
	// not in that model: dependencies between initiatives, about one for every
	// two initiatives, so the gap kind 13 is measured as well
	{model.RelDependsOn, model.TypeInitiative, model.TypeInitiative, 4},
}

// Relations of each business unit: one 'is part of' (except the first
// tenth, the roots), two 'performs', three 'uses'.
const (
	buPerforms = 2
	buUses     = 3
)

// attrsOf are the fields filled per type, as in a
// maintained inventory
// (about eight values per element).
var attrsOf = map[string][]string{
	model.TypeStrategy:     {model.AttrName, model.AttrDescription, model.AttrKind, model.AttrPriority, model.AttrLifecycleStatus, model.AttrState, model.AttrResponsible},
	model.TypeCapability:   {model.AttrName, model.AttrDescription, model.AttrHierarchyLevel, model.AttrMaturity, model.AttrStrategicImportance, model.AttrCapabilityKind, model.AttrLifecycleStatus, model.AttrState, model.AttrResponsible},
	model.TypeApplication:  {model.AttrName, model.AttrBusinessPurpose, model.AttrApplicationType, model.AttrVendor, model.AttrVersion, model.AttrCriticality, model.AttrLifecycleStatus, model.AttrState, model.AttrResponsible, model.AttrSupportAndOperations, model.AttrVendorSupportUntil},
	model.TypeITSystem:     {model.AttrName, model.AttrSystemKind, model.AttrOSAndVersion, model.AttrEnvironment, model.AttrLifecycleStatus, model.AttrState, model.AttrResponsible, model.AttrSupportAndOperations, model.AttrVendorSupportUntil},
	model.TypeHardware:     {model.AttrName, model.AttrDeviceType, model.AttrVendorAndModel, model.AttrSerialNumber, model.AttrPurchaseDate, model.AttrWarrantyUntil, model.AttrLifecycleStatus, model.AttrState, model.AttrResponsible},
	model.TypeLocation:     {model.AttrName, model.AttrLocationType, model.AttrAddressOrRegion, model.AttrOperator},
	model.TypeDataObject:   {model.AttrName, model.AttrDataClass, model.AttrProtectionNeed, model.AttrBusinessOwner, model.AttrRetentionPeriod},
	model.TypeInitiative:   {model.AttrName, model.AttrDescription, model.AttrStatus, model.AttrStartDate, model.AttrEndDate, model.AttrResponsible, model.AttrADMPhase},
	model.TypeBusinessUnit: {model.AttrName, model.AttrDescription, model.AttrResponsible},
}

// generator holds the state while writing one database.
type generator struct {
	rnd   *rand.Rand
	at    time.Time
	keys  map[string][]string // keys per type in creation order
	nRel  int
	nVal  int
	nConf int
}

func runGen(args []string) error {
	fs := flag.NewFlagSet("gen", flag.ExitOnError)
	n := fs.Int("n", 1000, "number of elements")
	out := fs.String("out", "", "database file to create (must not exist)")
	audit := fs.Int("audit", 0, "number of audit log entries")
	seed := fs.Uint64("seed", 1, "random seed")
	demo := fs.Bool("demo", false, "for trying out on screen: three accounts (access.txt) and an import file next to the database")
	fs.Parse(args)
	if *out == "" {
		return fmt.Errorf("-out is missing")
	}
	if err := guardPath(*out); err != nil {
		return err
	}
	if store.FileExists(*out) {
		return fmt.Errorf("%s exists; the generator only creates new databases", *out)
	}
	start := time.Now()
	repo, err := store.OpenSQLite(*out)
	if err != nil {
		return err
	}
	defer repo.Close()
	g := &generator{rnd: rand.New(rand.NewPCG(*seed, 9)), at: time.Date(2026, 11, 1, 8, 0, 0, 0, time.UTC), keys: map[string][]string{}}

	admin, err := g.accounts(repo)
	if err != nil {
		return err
	}
	t0 := time.Now()
	if err := g.elements(repo, *n); err != nil {
		return err
	}
	tElem := time.Since(t0)
	t0 = time.Now()
	partOf, err := g.relations(repo, *n)
	if err != nil {
		return err
	}
	tRel := time.Since(t0)
	t0 = time.Now()
	if err := g.audit(repo, admin, *audit); err != nil {
		return err
	}
	tAudit := time.Since(t0)
	if *demo {
		if err := g.demo(repo, *out); err != nil {
			return err
		}
	}
	repo.Close()
	st, err := os.Stat(*out)
	if err != nil {
		return err
	}
	fmt.Printf("generated %s: %d elements, %d relations (%d 'part of'), %d values (%d conflicts), %d audit entries\n",
		*out, *n, g.nRel, partOf.n, g.nVal, g.nConf, *audit)
	fmt.Printf("times: elements %s, relations %s (of which 'part of' %s), audit %s, total %s; file %.1f MB\n",
		round(tElem), round(tRel), round(partOf.d), round(tAudit), round(time.Since(start)), mb(st.Size()))
	return nil
}

// accounts creates the admin for the measurements (no password change
// required) and sets the priorities of both sources.
func (g *generator) accounts(repo store.Repository) (*model.User, error) {
	var admin *model.User
	err := repo.Update(func(tx store.Tx) (err error) {
		admin, err = accounts.CreateUser(tx, accounts.NewUser{Username: adminName, DisplayName: adminName, Role: model.RoleAdmin, Password: adminPassword}, g.at)
		if err != nil {
			return err
		}
		if err := tx.SetSource(srcFile, prioFile); err != nil {
			return err
		}
		return tx.SetSource(srcMonitor, prioMon)
	})
	return admin, err
}

func (g *generator) elements(repo store.Repository, n int) error {
	var plan []string // type per element, in the shares of typeShare
	for i := range n {
		pos := i % 1000
		acc := 0
		for _, ts := range typeShare {
			acc += ts.share
			if pos < acc {
				plan = append(plan, ts.typ)
				break
			}
		}
	}
	g.rnd.Shuffle(len(plan), func(i, j int) { plan[i], plan[j] = plan[j], plan[i] })
	for start := 0; start < n; start += batchSize {
		end := min(start+batchSize, n)
		err := repo.Update(func(tx store.Tx) error {
			for i := start; i < end; i++ {
				e := g.element(plan[i])
				if err := tx.PutElement(e); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (g *generator) element(typ string) *model.Element {
	no := len(g.keys[typ]) + 1
	key := fmt.Sprintf("%s%07d", model.KeyPrefix(lang.Default, typ), no)
	g.keys[typ] = append(g.keys[typ], key)
	e := &model.Element{Key: key, Type: typ, Attrs: map[string][]model.Value{}}
	def := model.TypeByID(typ)
	for _, a := range attrsOf[typ] {
		e.Attrs[a] = []model.Value{{Source: srcFile, V: g.value(def, a, typ, no), At: g.at}}
		g.nVal++
	}
	// the end never lies before the start: swap without a further random draw,
	// so the rest of the generated data stays the same
	if s, e2 := e.Attrs[model.AttrStartDate], e.Attrs[model.AttrEndDate]; len(s) == 1 && len(e2) == 1 && s[0].V > e2[0].V {
		s[0].V, e2[0].V = e2[0].V, s[0].V
	}
	// every tenth application and IT system: the second source disagrees
	if (typ == model.TypeApplication || typ == model.TypeITSystem) && no%10 == 0 {
		e.Attrs[model.AttrResponsible] = append(e.Attrs[model.AttrResponsible], model.Value{Source: srcMonitor, V: fmt.Sprintf("person %d", g.rnd.IntN(500)), At: g.at.Add(time.Hour), Via: model.ViaDelivery})
		g.nVal++
		g.nConf++
	}
	return e
}

// value returns a valid value for the field: enum values from the model,
// dates between 2025 and 2031, numbers in the allowed range.
func (g *generator) value(def *model.TypeDef, attr, typ string, no int) string {
	switch attr {
	case model.AttrName:
		return fmt.Sprintf("%s %d", typ, no)
	case model.AttrResponsible, model.AttrBusinessOwner:
		return fmt.Sprintf("person %d", g.rnd.IntN(500))
	case model.AttrHierarchyLevel:
		return fmt.Sprint(1 + g.rnd.IntN(3))
	case model.AttrMaturity:
		return fmt.Sprint(1 + g.rnd.IntN(5))
	case model.AttrLifecycleStatus:
		return pick(g.rnd, []string{model.LifecycleActive, model.LifecycleActive, model.LifecycleActive, model.LifecyclePhasingOut, model.LifecyclePlanned, model.LifecycleRetired})
	case model.AttrState:
		return pick(g.rnd, []string{model.StateCurrent, model.StateCurrent, model.StateCurrent, model.StateTarget})
	case model.AttrStartDate:
		return g.date(2025, 3)
	case model.AttrEndDate:
		return g.date(2026, 4)
	}
	d := def.Attr(attr)
	switch {
	case d == nil:
		return "?"
	case d.Kind == "enum":
		return pick(g.rnd, d.Enum)
	case d.Kind == "date":
		return g.date(2025, 7)
	case d.Kind == "int":
		return fmt.Sprint(1 + g.rnd.IntN(5))
	}
	return fmt.Sprintf("%s of %s %d", attr, typ, no)
}

func (g *generator) date(from, years int) string {
	d := time.Date(from, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, g.rnd.IntN(365*years))
	return d.Format(time.DateOnly)
}

func pick(r *rand.Rand, s []string) string { return s[r.IntN(len(s))] }

// timed counts the 'is part of' relations and their time separately: the ring
// check reads all of them for every new one.
type timed struct {
	n int
	d time.Duration
}

func (g *generator) relations(repo store.Repository, n int) (timed, error) {
	type rel struct{ typ, from, to, effect string }
	var plan []rel
	seen := map[string]bool{}
	add := func(r rel) {
		id := r.typ + "|" + r.from + "|" + r.to
		if r.from == r.to || seen[id] {
			return
		}
		seen[id] = true
		plan = append(plan, r)
	}
	effects := []string{model.EffectNew, model.EffectChanges, model.EffectReplaces, model.EffectRetires}
	for _, rs := range relShare {
		want := n * rs.n / 80
		from, to := g.keys[rs.from], g.keys[rs.to]
		if len(from) == 0 || len(to) == 0 {
			continue
		}
		for range want {
			i := g.rnd.IntN(len(from))
			var j int
			if rs.rel == model.RelPartOf {
				if i == 0 {
					continue
				}
				j = g.rnd.IntN(i) // parent created earlier: no rings
			} else {
				j = g.rnd.IntN(len(to))
			}
			r := rel{typ: rs.rel, from: from[i], to: to[j]}
			if rs.rel == model.RelAffects {
				r.effect = pick(g.rnd, effects)
			}
			add(r)
		}
	}
	bus, caps, apps := g.keys[model.TypeBusinessUnit], g.keys[model.TypeCapability], g.keys[model.TypeApplication]
	for i, b := range bus {
		if i >= len(bus)/10 && i > 0 {
			add(rel{typ: model.RelPartOf, from: b, to: bus[g.rnd.IntN(i)]})
		}
		for range buPerforms {
			if len(caps) > 0 {
				add(rel{typ: model.RelPerforms, from: b, to: caps[g.rnd.IntN(len(caps))]})
			}
		}
		for range buUses {
			if len(apps) > 0 {
				add(rel{typ: model.RelUses, from: b, to: apps[g.rnd.IntN(len(apps))]})
			}
		}
	}
	// 'is part of' last, to measure the ring check on its own
	var normal, parts []rel
	for _, r := range plan {
		if r.typ == model.RelPartOf {
			parts = append(parts, r)
		} else {
			normal = append(normal, r)
		}
	}
	write := func(list []rel) error {
		for start := 0; start < len(list); start += batchSize {
			end := min(start+batchSize, len(list))
			err := repo.Update(func(tx store.Tx) error {
				for _, r := range list[start:end] {
					m := &model.Relation{ID: r.typ + "|" + r.from + "|" + r.to, Type: r.typ, From: r.from, To: r.to, Attrs: map[string][]model.Value{}, CreatedBySource: srcFile}
					if r.effect != "" {
						m.Attrs[model.RelAttrEffect] = []model.Value{{Source: srcFile, V: r.effect, At: g.at}}
					}
					if err := tx.PutRelation(m); err != nil {
						return err
					}
				}
				return nil
			})
			if err != nil {
				return err
			}
		}
		return nil
	}
	if err := write(normal); err != nil {
		return timed{}, err
	}
	t0 := time.Now()
	if err := write(parts); err != nil {
		return timed{}, err
	}
	g.nRel = len(plan)
	return timed{n: len(parts), d: time.Since(t0)}, nil
}

// audit writes n audit log entries of all kinds, spread over a year.
func (g *generator) audit(repo store.Repository, admin *model.User, n int) error {
	for start := 0; start < n; start += batchSize {
		end := min(start+batchSize, n)
		err := repo.Update(func(tx store.Tx) error {
			for i := start; i < end; i++ {
				a := accounts.Actor{UserID: admin.ID, Remote: "127.0.0.1", Now: g.at.Add(-time.Duration(n-i) * 5 * time.Minute)}
				action := accounts.AuditActions[i%len(accounts.AuditActions)]
				if err := a.Log(tx, action, fmt.Sprintf("object %d", i), accounts.AuditDetails(nil)); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func round(d time.Duration) time.Duration {
	if d > time.Second {
		return d.Round(100 * time.Millisecond)
	}
	return d.Round(100 * time.Microsecond)
}

func mb(b int64) float64 { return float64(b) / (1 << 20) }
