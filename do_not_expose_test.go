package evm_test

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/andreyvit/evm"
	"github.com/andreyvit/evm/evmbind"
	"github.com/andreyvit/evm/evmcompiler"
	"github.com/andreyvit/evm/evmtest"
	"github.com/andreyvit/evm/kvo"
	"github.com/andreyvit/evm/kvo/codec/msgpack"
	"github.com/andreyvit/evm/kvo/codec/row2"
	"github.com/andreyvit/evm/values"
)

type DNEUserMFA struct {
	TOTPSecret string `kvo:"totp_secret" msgpack:"totp_secret"`
	BackupCode string `kvo:"backup_code" msgpack:"backup_code"`
}

type DNEProfile struct {
	Bio          string `kvo:"bio" msgpack:"bio"`
	InternalNote string `kvo:"internal_note" msgpack:"internal_note"`
}

type DNEUser struct {
	Name          string                 `kvo:"name" msgpack:"name"`
	Secret        string                 `kvo:"secret" msgpack:"secret"`
	MFA           *DNEUserMFA            `kvo:"mfa" msgpack:"mfa"`
	MFAList       []*DNEUserMFA          `kvo:"mfa_list" msgpack:"mfa_list"`
	MFAMap        map[string]*DNEUserMFA `kvo:"mfa_map" msgpack:"mfa_map"`
	Profile       *DNEProfile            `kvo:"profile" msgpack:"profile"`
	Profiles      []*DNEProfile          `kvo:"profiles" msgpack:"profiles"`
	ProfilesByKey map[string]*DNEProfile `kvo:"profiles_by_key" msgpack:"profiles_by_key"`
}

type dneEVMFixture struct {
	schema       *kvo.Schema
	mfaModel     *kvo.Model
	profileModel *kvo.Model
	userModel    *kvo.Model
	userBinding  *kvo.Binding
	db           evm.Package

	nameCode       kvo.PropCode
	secretCode     kvo.PropCode
	profileCode    kvo.PropCode
	internalNote   kvo.PropCode
	bioCode        kvo.PropCode
	mfaCode        kvo.PropCode
	totpSecretCode kvo.PropCode
}

func newDNEEVMFixture(t *testing.T) dneEVMFixture {
	t.Helper()
	s := kvo.NewSchema()
	mfaEntity := kvo.NewEntityType(s, "user_mfa", reflect.TypeFor[DNEUserMFA]())
	profileEntity := kvo.NewEntityType(s, "user_profile", reflect.TypeFor[DNEProfile]())
	userEntity := kvo.NewEntityType(s, "user", reflect.TypeFor[DNEUser]())

	name := kvo.NewStringProp[string](s, 1, "name", kvo.TMachineString)
	secret := kvo.NewStringProp[string](s, 2, "secret", kvo.TMachineString)
	totp := kvo.NewStringProp[string](s, 3, "totp_secret", kvo.TMachineString)
	backup := kvo.NewStringProp[string](s, 4, "backup_code", kvo.TMachineString)
	bio := kvo.NewStringProp[string](s, 5, "bio", kvo.TMachineString)
	internalNote := kvo.NewStringProp[string](s, 6, "internal_note", kvo.TMachineString)
	mfaCode := kvo.NewProp(s, 7, "mfa", mfaEntity, nil)
	mfaListCode := kvo.NewProp(s, 8, "mfa_list", kvo.ListOf(mfaEntity), nil)
	mfaMapCode := kvo.NewProp(s, 9, "mfa_map", kvo.MapOf(kvo.TMachineString, mfaEntity), nil)
	profileCode := kvo.NewProp(s, 10, "profile", profileEntity, nil)
	profilesCode := kvo.NewProp(s, 11, "profiles", kvo.ListOf(profileEntity), nil)
	profilesMapCode := kvo.NewProp(s, 12, "profiles_by_key", kvo.MapOf(kvo.TMachineString, profileEntity), nil)

	mfaModel := kvo.NewModel(s, mfaEntity, func(b *kvo.ModelBuilder) {
		b.Prop(totp)
		b.DoNotExposeToEVMGuests()
		b.Prop(backup)
	})
	profileModel := kvo.NewModel(s, profileEntity, func(b *kvo.ModelBuilder) {
		b.Prop(bio)
		b.Prop(internalNote, kvo.DoNotExposeToEVMGuests)
	})
	userModel := kvo.NewModel(s, userEntity, func(b *kvo.ModelBuilder) {
		b.Prop(name)
		b.Prop(secret, kvo.DoNotExposeToEVMGuests)
		b.Prop(s.MustPropByCode(mfaCode))
		b.Prop(s.MustPropByCode(mfaListCode))
		b.Prop(s.MustPropByCode(mfaMapCode))
		b.Prop(s.MustPropByCode(profileCode))
		b.Prop(s.MustPropByCode(profilesCode))
		b.Prop(s.MustPropByCode(profilesMapCode))
	})

	userBinding := kvo.Bind(reflect.TypeFor[DNEUser](), userModel)
	if userBinding.IsPartial() {
		t.Fatal("expected complete user binding")
	}
	db, err := evm.ModelPackage("db", s)
	if err != nil {
		t.Fatal(err)
	}
	db.Record(userModel, false).NativeAllocation = reflect.TypeFor[DNEUser]()
	db.Record(profileModel, false).NativeAllocation = reflect.TypeFor[DNEProfile]()
	evm.RegisterNativeCopies(&db)

	return dneEVMFixture{
		schema:         s,
		mfaModel:       mfaModel,
		profileModel:   profileModel,
		userModel:      userModel,
		userBinding:    userBinding,
		db:             db,
		nameCode:       name.Code(),
		secretCode:     secret.Code(),
		profileCode:    profileCode,
		internalNote:   internalNote.Code(),
		bioCode:        bio.Code(),
		mfaCode:        mfaCode,
		totpSecretCode: totp.Code(),
	}
}

func sampleDNEUser() DNEUser {
	return DNEUser{
		Name:    "before",
		Secret:  "top-secret",
		MFA:     &DNEUserMFA{TOTPSecret: "totp-xyz", BackupCode: "bk-999"},
		MFAList: []*DNEUserMFA{{TOTPSecret: "totp-list", BackupCode: "bk-list"}},
		MFAMap:  map[string]*DNEUserMFA{"primary": {TOTPSecret: "totp-map", BackupCode: "bk-map"}},
		Profile: &DNEProfile{Bio: "old-bio", InternalNote: "keep-note"},
		Profiles: []*DNEProfile{
			{Bio: "p1", InternalNote: "keep-p1"},
		},
		ProfilesByKey: map[string]*DNEProfile{
			"main": {Bio: "p2", InternalNote: "keep-p2"},
		},
	}
}

func TestDoNotExposeToEVMGuestsCompileAndLinkGuards(t *testing.T) {
	f := newDNEEVMFixture(t)

	// Hidden sub-model must not even be declared in ModelPackage.
	if f.db.Record(f.mfaModel, false) != nil || f.db.Record(f.mfaModel, true) != nil {
		t.Fatal("ModelPackage exposed DoNotExposeToEVMGuests model")
	}

	// All attempts to read, write, construct, or mention unexposed fields/models must fail to compile.
	badScripts := []struct {
		name string
		src  string
	}{
		{"read scalar secret", `import "db"; func Run(r *db.User) string { return r.secret }`},
		{"read scalar secret edit", `import "db"; func Run(r *db.UserEdit) string { return r.secret }`},
		{"write scalar secret", `import "db"; func Run(r *db.UserEdit) { r.secret = "hacked" }`},
		{"literal scalar secret", `import "db"; func Run() *db.User { return &db.User{secret: "hacked"} }`},
		{"literal scalar secret edit", `import "db"; func Run() *db.UserEdit { return &db.UserEdit{secret: "hacked"} }`},
		{"read hidden child", `import "db"; func Run(r *db.User) any { return r.mfa }`},
		{"read hidden child list", `import "db"; func Run(r *db.User) any { return r.mfa_list }`},
		{"read hidden child map", `import "db"; func Run(r *db.User) any { return r.mfa_map }`},
		{"type reference hidden model", `import "db"; func Run(m *db.UserMFA) {}`},
		{"type reference hidden edit model", `import "db"; func Run(m *db.UserMFAEdit) {}`},
		{"read nested hidden field", `import "db"; func Run(r *db.User) string { return r.profile.internal_note }`},
		{"write nested hidden field", `import "db"; func Run(r *db.UserEdit) { r.profile.internal_note = "hacked" }`},
		{"read list nested hidden field", `import "db"; func Run(r *db.User) string { return r.profiles[0].internal_note }`},
		{"read map nested hidden field", `import "db"; func Run(r *db.User) string { return r.profiles_by_key["main"].internal_note }`},
	}
	for _, tc := range badScripts {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := evmcompiler.Compile("bad.go", tc.src, f.db); err == nil {
				t.Fatalf("expected compile error for %s, got nil", tc.name)
			}
		})
	}

	// Generated guest declarations (PackageSource) must omit all unexposed fields,
	// comments, and hidden models.
	decl, err := evmcompiler.PackageSource("db", f.db)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"type User struct", "type UserEdit struct", "name", "string", "profile", "*UserProfile", "bio string"} {
		if !strings.Contains(decl, want) {
			t.Fatalf("PackageSource missing %q:\n%s", want, decl)
		}
	}
	for _, forbidden := range []string{"secret", "mfa", "UserMFA", "totp_secret", "backup_code", "internal_note", "Unavailable property"} {
		if strings.Contains(decl, forbidden) {
			t.Fatalf("PackageSource leaked %q:\n%s", forbidden, decl)
		}
	}

	// Defense-in-depth: crafted bytecode targeting an unexposed property must fail at Link.
	readMod, err := evmcompiler.Compile("read.go", `import "db"
func Read(r *db.User) string { return r.name }
func Write(r *db.UserEdit) { r.name = "ok" }`, f.db)
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []evm.ExtendedKind{evm.ExtendedGetKey, evm.ExtendedSetKey} {
		tampered := *readMod
		tampered.ExtendedOps = slices.Clone(readMod.ExtendedOps)
		found := false
		for i := range tampered.ExtendedOps {
			if tampered.ExtendedOps[i].Kind == kind {
				tampered.ExtendedOps[i].Index = f.secretCode
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("missing extended op kind %v", kind)
		}
		if _, err := evm.Link(&tampered, f.db); err == nil {
			t.Fatalf("Link accepted crafted %v targeting unexposed property", kind)
		}
	}

	// Crafted fused ExtendedGetChildKey targeting an unexposed child scalar must also fail at Link.
	childSchema := kvo.NewSchema()
	cEntity := kvo.NewEntityType(childSchema, "child")
	pEntity := kvo.NewEntityType(childSchema, "parent")
	visWord := kvo.NewSignedProp[int64](childSchema, 1, "vis", kvo.TInt64)
	hidWord := kvo.NewSignedProp[int64](childSchema, 2, "hid", kvo.TInt64)
	childProp := kvo.NewProp(childSchema, 3, "child", cEntity, nil)
	kvo.NewModel(childSchema, cEntity, func(b *kvo.ModelBuilder) {
		b.Prop(visWord)
		b.Prop(hidWord, kvo.DoNotExposeToEVMGuests)
	})
	kvo.NewModel(childSchema, pEntity, func(b *kvo.ModelBuilder) {
		b.Prop(childSchema.MustPropByCode(childProp))
	})
	childPkg, err := evm.ModelPackage("c", childSchema)
	if err != nil {
		t.Fatal(err)
	}
	fusedMod, err := evmcompiler.Compile("fused.go", `import "c"; func Read(p *c.Parent) int64 { return p.child.vis }`, childPkg)
	if err != nil {
		t.Fatal(err)
	}
	tamperedFused := *fusedMod
	tamperedFused.ExtendedOps = slices.Clone(fusedMod.ExtendedOps)
	foundFused := false
	for i := range tamperedFused.ExtendedOps {
		if tamperedFused.ExtendedOps[i].Kind == evm.ExtendedGetChildKey {
			tamperedFused.ExtendedOps[i].ChildKey = hidWord.Code()
			foundFused = true
			break
		}
	}
	if !foundFused {
		t.Fatal("expected ExtendedGetChildKey op")
	}
	if _, err := evm.Link(&tamperedFused, childPkg); err == nil {
		t.Fatal("Link accepted crafted ExtendedGetChildKey targeting unexposed child property")
	}
}

func TestDoNotExposeToEVMGuestsJSON(t *testing.T) {
	f := newDNEEVMFixture(t)
	mod, err := evmcompiler.Compile("json.go", `import "db"
func ReadJSON(r *db.User) any { return r.ToJSON() }
func EditJSON(r *db.UserEdit) any { r.name = "edited"; return r.ToJSON() }`, f.db)
	if err != nil {
		t.Fatal(err)
	}
	prog, err := evm.Link(mod, f.db)
	if err != nil {
		t.Fatal(err)
	}

	src := sampleDNEUser()
	mpRaw, err := msgpack.TryEncode(nil, reflect.ValueOf(src))
	if err != nil {
		t.Fatal(err)
	}
	records := map[string]kvo.Record{
		"native":      f.userBinding.Record(reflect.ValueOf(&src)),
		"MessagePack": f.userBinding.MessagePack(mpRaw),
		"Fast2":       f.userBinding.Encoded(row2.Trusted(f.userBinding.Encode(nil, reflect.ValueOf(src), row2.Fast2))),
		"Compact2":    f.userBinding.Encoded(row2.Trusted(f.userBinding.Encode(nil, reflect.ValueOf(src), row2.Compact2))),
	}

	assertNoLeaks := func(t *testing.T, raw []byte) {
		t.Helper()
		s := string(raw)
		for _, forbidden := range []string{"secret", "top-secret", "mfa", "totp-xyz", "bk-999", "internal_note", "keep-note", "keep-p1", "keep-p2"} {
			if strings.Contains(s, forbidden) {
				t.Fatalf("guest JSON leaked %q: %s", forbidden, s)
			}
		}
	}

	for name, rec := range records {
		t.Run("immutable/"+name, func(t *testing.T) {
			var out [1]values.Value
			if err := evmtest.New(prog).Run(context.Background(), "ReadJSON", []values.Value{rec.Value()}, out[:]); err != nil {
				t.Fatal(err)
			}
			raw, err := prog.EncodeJSON(context.Background(), out[0], 1<<16)
			if err != nil {
				t.Fatal(err)
			}
			assertNoLeaks(t, raw)
			var got map[string]any
			if err := json.Unmarshal(raw, &got); err != nil {
				t.Fatal(err)
			}
			if got["name"] != "before" {
				t.Fatalf("got name = %v, want before", got["name"])
			}

			// Host with IncludeUnexposedToEVMGuests: true still sees everything.
			hostFull := rec.ToJSON(f.userModel, kvo.JSONOptions{IncludeUnexposedToEVMGuests: true})
			if hostFull["secret"] != "top-secret" {
				t.Fatalf("host full ToJSON missing secret: %#v", hostFull)
			}
			if hostDefault := rec.ToJSON(f.userModel, kvo.JSONOptions{}); hostDefault["secret"] != nil {
				t.Fatalf("host default ToJSON leaked secret: %#v", hostDefault)
			}
		})
	}

	// Mutable ToJSON (both native and encoded row2) must omit unexposed fields too.
	t.Run("mutable/native", func(t *testing.T) {
		copyRow := sampleDNEUser()
		arg, err := evm.NativeMutableRecordValue(f.userModel, f.userBinding.Record(reflect.ValueOf(&copyRow)))
		if err != nil {
			t.Fatal(err)
		}
		var out [1]values.Value
		if err := evmtest.New(prog).Run(context.Background(), "EditJSON", []values.Value{arg}, out[:]); err != nil {
			t.Fatal(err)
		}
		raw, err := prog.EncodeJSON(context.Background(), out[0], 1<<16)
		if err != nil {
			t.Fatal(err)
		}
		assertNoLeaks(t, raw)
		if !strings.Contains(string(raw), `"name":"edited"`) {
			t.Fatalf("missing updated name: %s", raw)
		}
		if copyRow.Secret != "top-secret" || copyRow.MFA.TOTPSecret != "totp-xyz" {
			t.Fatalf("mutable ToJSON corrupted hidden fields: %+v", copyRow)
		}
	})

	t.Run("mutable/row2", func(t *testing.T) {
		ctx, scope := evm.WithRecords(context.Background())
		defer scope.Close()
		encoded := f.userBinding.Encode(nil, reflect.ValueOf(src), row2.Compact2)
		edit := kvo.EditEncoded(row2.Edit(row2.Trusted(encoded))).WithModel(f.userModel)
		var out [1]values.Value
		if err := evmtest.New(prog).Run(ctx, "EditJSON", []values.Value{scope.EditRecord(f.userModel, edit)}, out[:]); err != nil {
			t.Fatal(err)
		}
		raw, err := prog.EncodeJSON(context.Background(), out[0], 1<<16)
		if err != nil {
			t.Fatal(err)
		}
		assertNoLeaks(t, raw)
		if !strings.Contains(string(raw), `"name":"edited"`) {
			t.Fatalf("missing updated name: %s", raw)
		}
		var decoded DNEUser
		if err := f.userBinding.TryDecode(edit.Snapshot().Raw(), reflect.ValueOf(&decoded).Elem()); err != nil {
			t.Fatal(err)
		}
		if decoded.Name != "edited" || decoded.Secret != "top-secret" || decoded.MFA.TOTPSecret != "totp-xyz" || decoded.Profile.InternalNote != "keep-note" {
			t.Fatalf("row2 edit lost hidden fields: %+v", decoded)
		}
	})
}

func TestDoNotExposeToEVMGuestsReadModifyWriteAndCreate(t *testing.T) {
	f := newDNEEVMFixture(t)
	userRead := f.db.Record(f.userModel, false)
	userEdit := f.db.Record(f.userModel, true)

	origNative := sampleDNEUser()
	origCompact := f.userBinding.Encode(nil, reflect.ValueOf(origNative), row2.Compact2)
	origFast := f.userBinding.Encode(nil, reflect.ValueOf(origNative), row2.Fast2)
	origMP, err := msgpack.TryEncode(nil, reflect.ValueOf(origNative))
	if err != nil {
		t.Fatal(err)
	}

	var savedNative []*DNEUser
	var savedEncoded []DNEUser
	var savedZero DNEUser
	var savedZeroCalled bool

	host := evm.Package{Path: "host", Functions: []evm.ExternalFunction{
		{Name: "GetNative", Signature: evm.Signature{Results: []*values.Type{userRead.Pointer}}, Call: func(c *evm.VM) error {
			return c.SetRecordResult(f.userModel, f.userBinding.Record(reflect.ValueOf(&origNative)))
		}},
		{Name: "GetCompact2", Signature: evm.Signature{Results: []*values.Type{userRead.Pointer}}, Call: func(c *evm.VM) error {
			return c.SetRecordResult(f.userModel, f.userBinding.Encoded(row2.Trusted(origCompact)))
		}},
		{Name: "GetFast2", Signature: evm.Signature{Results: []*values.Type{userRead.Pointer}}, Call: func(c *evm.VM) error {
			return c.SetRecordResult(f.userModel, f.userBinding.Encoded(row2.Trusted(origFast)))
		}},
		{Name: "GetMsgPack", Signature: evm.Signature{Results: []*values.Type{userRead.Pointer}}, Call: func(c *evm.VM) error {
			return c.SetRecordResult(f.userModel, f.userBinding.MessagePack(origMP))
		}},
		{Name: "EditNative", Signature: evm.Signature{Params: []*values.Type{userRead.Pointer}, Results: []*values.Type{userEdit.Pointer}}, Call: func(c *evm.VM) error {
			r, err := c.Record(c.CallArgument(0), f.userModel)
			if err != nil {
				return err
			}
			v, err := evm.NativeMutableRecordValue(f.userModel, r)
			if err != nil {
				return err
			}
			c.SetCallResult(0, v)
			return nil
		}},
		{Name: "NewNative", Signature: evm.Signature{Results: []*values.Type{userEdit.Pointer}}, Call: func(c *evm.VM) error {
			fresh := &DNEUser{}
			v, err := evm.NativeMutableRecordValue(f.userModel, f.userBinding.Record(reflect.ValueOf(fresh)))
			if err != nil {
				return err
			}
			c.SetCallResult(0, v)
			return nil
		}},
		{Name: "NewEncoded", Signature: evm.Signature{Results: []*values.Type{userEdit.Pointer}}, Call: func(c *evm.VM) error {
			edit := kvo.EditEncoded(row2.Edit(row2.Empty(row2.Compact2))).WithModel(f.userModel)
			return c.SetEditRecordResult(f.userModel, edit)
		}},
		{Name: "SaveNative", Signature: evm.Signature{Params: []*values.Type{userEdit.Pointer}}, Call: func(c *evm.VM) error {
			r, err := evm.NativeMutableRecord(c.CallArgument(0), f.userModel)
			if err != nil {
				return err
			}
			savedNative = append(savedNative, r.NativePointer().(*DNEUser))
			return nil
		}},
		{Name: "SaveEncoded", Signature: evm.Signature{Params: []*values.Type{userEdit.Pointer}}, Call: func(c *evm.VM) error {
			if err := c.FlushMutableRecord(c.CallArgument(0), f.userModel); err != nil {
				return err
			}
			edit, _, err := c.MutableRecord(c.CallArgument(0), f.userModel)
			if err != nil {
				return err
			}
			var decoded DNEUser
			if err := f.userBinding.TryDecodeRecord(edit.Record(), reflect.ValueOf(&decoded).Elem()); err != nil {
				return err
			}
			savedEncoded = append(savedEncoded, decoded)
			return nil
		}},
		{Name: "SaveImmutable", Signature: evm.Signature{Params: []*values.Type{userRead.Pointer}}, Call: func(c *evm.VM) error {
			r, err := c.Record(c.CallArgument(0), f.userModel)
			if err != nil {
				return err
			}
			savedZeroCalled = true
			if r.Missing() {
				savedZero = DNEUser{}
				return nil
			}
			return f.userBinding.TryDecodeRecord(r, reflect.ValueOf(&savedZero).Elem())
		}},
	}}

	mod, err := evmcompiler.Compile("rw.go", `import("db";"host")
func MutateEdit(e *db.UserEdit) {
	e.name = "updated"
	e.profile.bio = "new-bio"
}
func copyAndMutate(src *db.User) {
	copied := src.NativeCopy()
	e := host.EditNative(copied)
	e.name = "from-copy"
	e.profile.bio = "copy-bio"
	host.SaveNative(e)
}
func CopyAndMutateAll() {
	copyAndMutate(host.GetNative())
	copyAndMutate(host.GetCompact2())
	copyAndMutate(host.GetFast2())
	copyAndMutate(host.GetMsgPack())
}
func CreateNew() {
	n := host.NewNative()
	n.name = "fresh-native"
	host.SaveNative(n)

	e := host.NewEncoded()
	e.name = "fresh-encoded"
	host.SaveEncoded(e)

	z := &db.User{}
	host.SaveImmutable(z)
}
`, f.db, host)
	if err != nil {
		t.Fatal(err)
	}
	prog, err := evm.Link(mod, f.db, host)
	if err != nil {
		t.Fatal(err)
	}

	checkPreserved := func(t *testing.T, got DNEUser, wantName, wantBio string) {
		t.Helper()
		if got.Name != wantName {
			t.Fatalf("Name = %q, want %q", got.Name, wantName)
		}
		if got.Secret != "top-secret" {
			t.Fatalf("Secret = %q, want top-secret", got.Secret)
		}
		if got.MFA == nil || got.MFA.TOTPSecret != "totp-xyz" || got.MFA.BackupCode != "bk-999" {
			t.Fatalf("MFA corrupted: %+v", got.MFA)
		}
		if len(got.MFAList) != 1 || got.MFAList[0].TOTPSecret != "totp-list" {
			t.Fatalf("MFAList corrupted: %+v", got.MFAList)
		}
		if got.MFAMap["primary"] == nil || got.MFAMap["primary"].TOTPSecret != "totp-map" {
			t.Fatalf("MFAMap corrupted: %+v", got.MFAMap)
		}
		if got.Profile == nil || got.Profile.Bio != wantBio || got.Profile.InternalNote != "keep-note" {
			t.Fatalf("Profile corrupted: %+v", got.Profile)
		}
		if len(got.Profiles) != 1 || got.Profiles[0].InternalNote != "keep-p1" {
			t.Fatalf("Profiles corrupted: %+v", got.Profiles)
		}
		if got.ProfilesByKey["main"] == nil || got.ProfilesByKey["main"].InternalNote != "keep-p2" {
			t.Fatalf("ProfilesByKey corrupted: %+v", got.ProfilesByKey)
		}
	}

	// 1 & 2: Direct read-modify-write on encoded Compact2 and Fast2 records.
	for _, tc := range []struct {
		name string
		raw  []byte
	}{
		{"Compact2", origCompact},
		{"Fast2", origFast},
	} {
		t.Run("edit/"+tc.name, func(t *testing.T) {
			ctx, scope := evm.WithRecords(context.Background())
			defer scope.Close()
			edit := kvo.EditEncoded(row2.Edit(row2.Trusted(tc.raw))).WithModel(f.userModel)
			if err := evmtest.New(prog).Run(ctx, "MutateEdit", []values.Value{scope.EditRecord(f.userModel, edit)}, nil); err != nil {
				t.Fatal(err)
			}
			var decoded DNEUser
			if err := f.userBinding.TryDecode(edit.Snapshot().Raw(), reflect.ValueOf(&decoded).Elem()); err != nil {
				t.Fatal(err)
			}
			checkPreserved(t, decoded, "updated", "new-bio")
		})
	}

	// 3: Direct read-modify-write on encoded MessagePack record.
	t.Run("edit/MessagePack", func(t *testing.T) {
		ctx, scope := evm.WithRecords(context.Background())
		defer scope.Close()
		edit := f.userBinding.MessagePack(origMP).Edit()
		if err := evmtest.New(prog).Run(ctx, "MutateEdit", []values.Value{scope.EditRecord(f.userModel, edit)}, nil); err != nil {
			t.Fatal(err)
		}
		var decoded DNEUser
		if err := msgpack.TryDecode(edit.MessagePack(), reflect.ValueOf(&decoded).Elem()); err != nil {
			t.Fatal(err)
		}
		checkPreserved(t, decoded, "updated", "new-bio")
	})

	// 4: Direct read-modify-write on live native Go struct.
	t.Run("edit/native", func(t *testing.T) {
		live := sampleDNEUser()
		arg, err := evm.NativeMutableRecordValue(f.userModel, f.userBinding.Record(reflect.ValueOf(&live)))
		if err != nil {
			t.Fatal(err)
		}
		if err := evmtest.New(prog).Run(context.Background(), "MutateEdit", []values.Value{arg}, nil); err != nil {
			t.Fatal(err)
		}
		checkPreserved(t, live, "updated", "new-bio")
	})

	// 5: NativeCopy() from native, Compact2, Fast2, and MessagePack + mutate visible fields + save.
	t.Run("NativeCopy_and_mutate", func(t *testing.T) {
		savedNative = nil
		if err := evmtest.New(prog).Run(context.Background(), "CopyAndMutateAll", nil, nil); err != nil {
			t.Fatal(err)
		}
		if len(savedNative) != 4 {
			t.Fatalf("got %d saved rows, want 4", len(savedNative))
		}
		for i, got := range savedNative {
			if got == &origNative {
				t.Fatalf("saved row %d aliased original pointer", i)
			}
			checkPreserved(t, *got, "from-copy", "copy-bio")
		}
		if origNative.Name != "before" || origNative.Secret != "top-secret" {
			t.Fatalf("original native row mutated: %+v", origNative)
		}
	})

	// 6: Brand-new row creation leaves unexposed fields at zero value.
	t.Run("create_new", func(t *testing.T) {
		savedNative = nil
		savedEncoded = nil
		savedZeroCalled = false
		ctx, scope := evm.WithRecords(context.Background())
		defer scope.Close()
		if err := evmtest.New(prog).Run(ctx, "CreateNew", nil, nil); err != nil {
			t.Fatal(err)
		}
		if len(savedNative) != 1 || savedNative[0].Name != "fresh-native" || savedNative[0].Secret != "" || savedNative[0].MFA != nil {
			t.Fatalf("fresh native row unexpected: %+v", savedNative)
		}
		if len(savedEncoded) != 1 || savedEncoded[0].Name != "fresh-encoded" || savedEncoded[0].Secret != "" || savedEncoded[0].MFA != nil {
			t.Fatalf("fresh encoded row unexpected: %+v", savedEncoded)
		}
		if !savedZeroCalled || savedZero.Name != "" || savedZero.Secret != "" || savedZero.MFA != nil {
			t.Fatalf("zero immutable row unexpected: called=%v row=%+v", savedZeroCalled, savedZero)
		}
	})
}

type dneBindHost struct {
	user *DNEUser
}

func (h *dneBindHost) Get(_ *evm.VM) *DNEUser     { return h.user }
func (h *dneBindHost) Save(_ *evm.VM, u *DNEUser) { h.user = u }

func TestDoNotExposeToEVMGuestsEvmbindAndStub(t *testing.T) {
	f := newDNEEVMFixture(t)
	nativePath := reflect.TypeFor[DNEUser]().PkgPath()

	modelFS := fstest.MapFS{"model.go": {Data: []byte(`package model
type DNEUser struct {
	Name   string
	Secret string
	MFA    *DNEUserMFA
}
type DNEUserMFA struct {
	TOTPSecret string
}
`)}}
	dep, err := evmbind.New("model", modelFS, evmbind.Options{
		Only:          []string{"DNEUser"},
		Models:        &f.db,
		NativePackage: nativePath,
	})
	if err != nil {
		t.Fatal(err)
	}
	if dep.Type("*DNEUser") != f.db.Record(f.userModel, false).Pointer {
		t.Fatal("evmbind did not map DNEUser to KVO record type")
	}
	if dep.Type("*DNEUserMFA") != nil {
		t.Fatal("evmbind exposed DoNotExposeToEVMGuests model DNEUserMFA")
	}

	hostFS := fstest.MapFS{"host.go": {Data: []byte(`package host
import "native/model"
func Get() *model.DNEUser
func Save(u *model.DNEUser)
`)}}
	hostSchema, err := evmbind.New("host", hostFS, evmbind.Options{
		Imports: map[string]*evmbind.Schema{"native/model": dep},
		Host:    reflect.TypeFor[*dneBindHost](),
		Mutable: map[string]evmbind.MutableSlots{
			"Get":  {Results: []int{0}},
			"Save": {Params: []int{0}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Verify evmbind generated wrapper code builds cleanly and PackageSource stub
	// omits unexposed fields and models.
	gen, err := evmbind.Generate("host", "example/host", "bindings", hostFS, evmbind.Options{
		Imports: map[string]*evmbind.Schema{"native/model": dep},
		Mutable: map[string]evmbind.MutableSlots{
			"Get":  {Results: []int{0}},
			"Save": {Params: []int{0}},
		},
	})
	if err != nil || len(gen) == 0 {
		t.Fatalf("evmbind.Generate failed: %v", err)
	}
	stub, err := evmcompiler.PackageSource("db", f.db, dep.Package(), hostSchema.Package())
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"secret", "mfa", "UserMFA", "totp_secret", "internal_note"} {
		if strings.Contains(stub, forbidden) {
			t.Fatalf("stub leaked %q:\n%s", forbidden, stub)
		}
	}

	instance := &dneBindHost{user: func() *DNEUser { u := sampleDNEUser(); return &u }()}
	pkgs := []evm.Package{f.db, dep.Package(), hostSchema.Bind(instance)}

	if _, err := evmcompiler.Compile("bad.go", `import "host"; func Run() string { return host.Get().secret }`, pkgs...); err == nil {
		t.Fatal("guest compiled read of unexposed field through evmbind host")
	}

	mod, err := evmcompiler.Compile("ok.go", `import "host"
func Run() {
	u := host.Get()
	u.name = "via-evmbind"
	host.Save(u)
}`, pkgs...)
	if err != nil {
		t.Fatal(err)
	}
	prog, err := evm.Link(mod, pkgs...)
	if err != nil {
		t.Fatal(err)
	}
	if err := evmtest.New(prog).Run(context.Background(), "Run", nil, nil); err != nil {
		t.Fatal(err)
	}
	if instance.user.Name != "via-evmbind" || instance.user.Secret != "top-secret" || instance.user.MFA.TOTPSecret != "totp-xyz" {
		t.Fatalf("evmbind mutation lost unexposed fields: %+v", instance.user)
	}
}
