package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
)

// Accounts of a database for trying out on screen (gen -demo).
var demoAccounts = []struct{ name, role string }{
	{"verwalter", model.RoleAdmin},
	{"pfleger", model.RoleMaintainer},
	{"leser", model.RoleReader},
}

// demo adds three accounts with readable passwords (written to
// access.txt next to the database), makes the maintainer responsible for
// some applications and the top capabilities (inherited downwards), and
// writes a small import file in the simple template.
func (g *generator) demo(repo store.Repository, db string) error {
	dir := filepath.Dir(db)
	lines := fmt.Sprintf("Throw-away database %s, created %s\n", db, time.Now().Format(time.DateTime))
	var maint *model.User
	err := repo.Update(func(tx store.Tx) error {
		for _, a := range demoAccounts {
			pw := accounts.ReadablePassword()
			u, err := accounts.CreateUser(tx, accounts.NewUser{Username: a.name, DisplayName: a.name, Role: a.role, Password: pw}, g.at)
			if err != nil {
				return err
			}
			if a.role == model.RoleMaintainer {
				maint = u
			}
			lines += fmt.Sprintf("%-10s %-11s %s\n", a.name, a.role, pw)
		}
		var mine []string
		apps, caps := g.keys[model.TypeApplication], g.keys[model.TypeCapability]
		for i := 0; i < len(apps) && len(mine) < 30; i += 7 {
			mine = append(mine, apps[i])
		}
		mine = append(mine, caps[:min(5, len(caps))]...)
		for _, k := range mine {
			if err := tx.SetMaintainers(k, []store.Maintainer{{Kind: store.MaintAccount, Ref: maint.ID, At: g.at}}); err != nil {
				return err
			}
		}
		lines += fmt.Sprintf("maintainer 'pfleger' maintains %d elements directly, for example %s\n", len(mine), mine[0])
		return nil
	})
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "access.txt"), []byte(lines), 0o600); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "import-sample.xlsx"), g.demoImport(), 0o644)
}

// demoImport is an import file in the simple template (applications):
// 50 existing applications with a new person responsible, 50 new ones.
func (g *generator) demoImport() []byte {
	sh := importer.TmplSimple.Sheets[0]
	lng := lang.Default
	rows := [][]string{sh.Headers(lng)}
	apps := g.keys[model.TypeApplication]
	life := []string{model.LifecycleActive, model.LifecyclePhasingOut, model.LifecyclePlanned}
	crit := []string{model.CritLow, model.CritImportant, model.CritBusinessCritical}
	for i := range 100 {
		key := fmt.Sprintf("%s%07d", model.KeyPrefix(lng, model.TypeApplication), len(apps)+1+i)
		name := fmt.Sprintf("%s %d", model.TypeApplication, len(apps)+1+i)
		if i < 50 && i < len(apps) {
			key, name = apps[i*len(apps)/50], ""
		}
		row := []string{key}
		for _, c := range sh.Cols {
			switch c {
			case model.AttrName:
				row = append(row, name)
			case model.AttrResponsible:
				row = append(row, fmt.Sprintf("person %d", 500+i))
			case model.AttrLifecycleStatus:
				row = append(row, lang.EnumLabel(lng, c, life[i%3]))
			case model.AttrCriticality:
				row = append(row, lang.EnumLabel(lng, c, crit[i%3]))
			case model.AttrVendorSupportUntil:
				row = append(row, time.Date(2027, time.Month(1+i%12), 1, 0, 0, 0, 0, time.UTC).Format("02.01.2006"))
			default:
				row = append(row, "")
			}
		}
		rows = append(rows, append(row, ""))
	}
	b, err := importer.WriteXLSX([]importer.XlsxSheet{{Name: sh.Name(lng), Rows: rows, Header: true}})
	if err != nil {
		panic(err)
	}
	return b
}
