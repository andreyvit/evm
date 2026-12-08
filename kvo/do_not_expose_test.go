package kvo_test

import (
	"reflect"
	"testing"

	"github.com/andreyvit/evm/kvo"
	"github.com/andreyvit/evm/kvo/codec/msgpack"
	"github.com/andreyvit/evm/kvo/codec/row2"
	"github.com/andreyvit/evm/values"
)

type dneMFA struct {
	TOTPSecret string `kvo:"totp_secret" msgpack:"totp_secret"`
	BackupCode string `kvo:"backup_code" msgpack:"backup_code"`
}

type dneProfile struct {
	Bio          string `kvo:"bio" msgpack:"bio"`
	InternalNote string `kvo:"internal_note" msgpack:"internal_note"`
}

type dneUser struct {
	Name          string                 `kvo:"name" msgpack:"name"`
	Secret        string                 `kvo:"secret" msgpack:"secret"`
	MFA           *dneMFA                `kvo:"mfa" msgpack:"mfa"`
	MFAList       []*dneMFA              `kvo:"mfa_list" msgpack:"mfa_list"`
	MFAMap        map[string]*dneMFA     `kvo:"mfa_map" msgpack:"mfa_map"`
	Profile       *dneProfile            `kvo:"profile" msgpack:"profile"`
	Profiles      []*dneProfile          `kvo:"profiles" msgpack:"profiles"`
	ProfilesByKey map[string]*dneProfile `kvo:"profiles_by_key" msgpack:"profiles_by_key"`
}

type dneFixture struct {
	schema          *kvo.Schema
	mfaModel        *kvo.Model
	profileModel    *kvo.Model
	userModel       *kvo.Model
	nameProp        kvo.StringPropRef[string]
	secretProp      kvo.StringPropRef[string]
	totpProp        kvo.StringPropRef[string]
	backupProp      kvo.StringPropRef[string]
	bioProp         kvo.StringPropRef[string]
	noteProp        kvo.StringPropRef[string]
	mfaCode         kvo.PropCode
	mfaListCode     kvo.PropCode
	mfaMapCode      kvo.PropCode
	profileCode     kvo.PropCode
	profilesCode    kvo.PropCode
	profilesMapCode kvo.PropCode
}

func newDNEFixture() dneFixture {
	s := kvo.NewSchema()
	mfaEntity := kvo.NewEntityType(s, "user_mfa", reflect.TypeFor[dneMFA]())
	profileEntity := kvo.NewEntityType(s, "user_profile", reflect.TypeFor[dneProfile]())
	userEntity := kvo.NewEntityType(s, "user", reflect.TypeFor[dneUser]())

	f := dneFixture{
		schema:          s,
		nameProp:        kvo.NewStringProp[string](s, 1, "name", kvo.TMachineString),
		secretProp:      kvo.NewStringProp[string](s, 2, "secret", kvo.TMachineString),
		totpProp:        kvo.NewStringProp[string](s, 3, "totp_secret", kvo.TMachineString),
		backupProp:      kvo.NewStringProp[string](s, 4, "backup_code", kvo.TMachineString),
		bioProp:         kvo.NewStringProp[string](s, 5, "bio", kvo.TMachineString),
		noteProp:        kvo.NewStringProp[string](s, 6, "internal_note", kvo.TMachineString),
		mfaCode:         kvo.NewProp(s, 7, "mfa", mfaEntity, nil),
		mfaListCode:     kvo.NewProp(s, 8, "mfa_list", kvo.ListOf(mfaEntity), nil),
		mfaMapCode:      kvo.NewProp(s, 9, "mfa_map", kvo.MapOf(kvo.TMachineString, mfaEntity), nil),
		profileCode:     kvo.NewProp(s, 10, "profile", profileEntity, nil),
		profilesCode:    kvo.NewProp(s, 11, "profiles", kvo.ListOf(profileEntity), nil),
		profilesMapCode: kvo.NewProp(s, 12, "profiles_by_key", kvo.MapOf(kvo.TMachineString, profileEntity), nil),
	}

	// Mark DoNotExposeToEVMGuests in the middle so props added both before and
	// after are covered at NewModel finalization.
	f.mfaModel = kvo.NewModel(s, mfaEntity, func(b *kvo.ModelBuilder) {
		b.Prop(f.totpProp)
		b.DoNotExposeToEVMGuests()
		b.Prop(f.backupProp)
	})
	f.profileModel = kvo.NewModel(s, profileEntity, func(b *kvo.ModelBuilder) {
		b.Prop(f.bioProp)
		b.Prop(f.noteProp, kvo.DoNotExposeToEVMGuests)
	})
	f.userModel = kvo.NewModel(s, userEntity, func(b *kvo.ModelBuilder) {
		b.Prop(f.nameProp)
		b.Prop(f.secretProp, kvo.DoNotExposeToEVMGuests)
		b.Prop(s.MustPropByCode(f.mfaCode))
		b.Prop(s.MustPropByCode(f.mfaListCode))
		b.Prop(s.MustPropByCode(f.mfaMapCode))
		b.Prop(s.MustPropByCode(f.profileCode))
		b.Prop(s.MustPropByCode(f.profilesCode))
		b.Prop(s.MustPropByCode(f.profilesMapCode))
	})
	return f
}

func TestDoNotExposeToEVMGuestsFlagAndHelpers(t *testing.T) {
	// Reject DoNotExposeToEVMGuests on NewProp (must be per-model only).
	expectPanicError(t, kvo.ErrPropOption, func() {
		s := kvo.NewSchema()
		kvo.NewProp(s, 1, "secret", kvo.TMachineString, func(b *kvo.PropBuilder) {
			b.Flags = kvo.DoNotExposeToEVMGuests
		})
	}, "DoNotExposeToEVMGuests")

	// Reject DoNotExposeToEVMGuests via MapCodec.Prop defaults too.
	expectPanicError(t, kvo.ErrPropOption, func() {
		s := kvo.NewSchema()
		mc := kvo.NewMapCodec(kvo.MapOf(kvo.TMachineString, kvo.TMachineString), values.StringCodec[string](), values.StringCodec[string]())
		mc.Prop(s, 1, "secrets", kvo.DoNotExposeToEVMGuests)
	}, "DoNotExposeToEVMGuests")

	// Nil model helpers are safe and fail closed.
	if (*kvo.Model)(nil).IsModelExposedToEVMGuests() {
		t.Fatal("nil model reported exposed")
	}
	if (*kvo.Model)(nil).IsExposedToEVMGuests(1) {
		t.Fatal("nil model prop reported exposed")
	}

	f := newDNEFixture()

	if !f.userModel.IsModelExposedToEVMGuests() || !f.profileModel.IsModelExposedToEVMGuests() {
		t.Fatal("exposed models reported unexposed")
	}
	if f.mfaModel.IsModelExposedToEVMGuests() {
		t.Fatal("UserMFA reported exposed")
	}
	for _, code := range []kvo.PropCode{f.totpProp.Code(), f.backupProp.Code()} {
		if f.mfaModel.PropFlags(code)&kvo.DoNotExposeToEVMGuests == 0 {
			t.Fatalf("UserMFA prop %d missing DoNotExposeToEVMGuests flag", code)
		}
		if f.mfaModel.IsExposedToEVMGuests(code) {
			t.Fatalf("UserMFA prop %d reported exposed", code)
		}
	}

	// Same property code can be unexposed on one model and exposed on another.
	otherEntity := kvo.NewEntityType(f.schema, "other_view")
	otherModel := kvo.NewModel(f.schema, otherEntity, func(b *kvo.ModelBuilder) {
		b.Prop(f.secretProp)
	})
	if f.userModel.IsExposedToEVMGuests(f.secretProp.Code()) {
		t.Fatal("user.secret reported exposed")
	}
	if !otherModel.IsExposedToEVMGuests(f.secretProp.Code()) {
		t.Fatal("other_view.secret reported unexposed")
	}

	// Inlining a DoNotExposeToEVMGuests model propagates the flag to inlined props.
	inlinedEntity := kvo.NewEntityType(f.schema, "with_inlined_mfa")
	inlinedModel := kvo.NewModel(f.schema, inlinedEntity, func(b *kvo.ModelBuilder) {
		b.Prop(f.nameProp)
		b.Inline(f.mfaModel)
	})
	if !inlinedModel.IsExposedToEVMGuests(f.nameProp.Code()) {
		t.Fatal("inlinedModel.name reported unexposed")
	}
	if inlinedModel.IsExposedToEVMGuests(f.totpProp.Code()) || inlinedModel.IsExposedToEVMGuests(f.backupProp.Code()) {
		t.Fatal("inlined UserMFA props reported exposed")
	}

	// Direct, list, and map references to UserMFA are unexposed even without per-prop flag.
	for _, code := range []kvo.PropCode{f.secretProp.Code(), f.mfaCode, f.mfaListCode, f.mfaMapCode, 9999} {
		if f.userModel.IsExposedToEVMGuests(code) {
			t.Fatalf("user prop %d reported exposed", code)
		}
	}
	for _, code := range []kvo.PropCode{f.nameProp.Code(), f.profileCode, f.profilesCode, f.profilesMapCode} {
		if !f.userModel.IsExposedToEVMGuests(code) {
			t.Fatalf("user prop %d reported unexposed", code)
		}
	}
	if !f.profileModel.IsExposedToEVMGuests(f.bioProp.Code()) || f.profileModel.IsExposedToEVMGuests(f.noteProp.Code()) {
		t.Fatal("profile exposure mismatch")
	}
}

func TestDoNotExposeToEVMGuestsCompletenessAndRoundTrip(t *testing.T) {
	f := newDNEFixture()
	if f.userModel.IsPartial() || f.mfaModel.IsPartial() || f.profileModel.IsPartial() {
		t.Fatal("models with DoNotExposeToEVMGuests must remain complete, not partial")
	}
	binding := kvo.Bind(reflect.TypeFor[dneUser](), f.userModel)
	if binding.IsPartial() {
		t.Fatal("binding must not be partial")
	}
	want := dneUser{
		Name:    "Alice",
		Secret:  "top-secret",
		MFA:     &dneMFA{TOTPSecret: "totp-1", BackupCode: "bk-1"},
		MFAList: []*dneMFA{{TOTPSecret: "totp-2", BackupCode: "bk-2"}},
		MFAMap:  map[string]*dneMFA{"primary": {TOTPSecret: "totp-3", BackupCode: "bk-3"}},
		Profile: &dneProfile{Bio: "hello", InternalNote: "vip-note"},
		Profiles: []*dneProfile{
			{Bio: "p1", InternalNote: "note-1"},
		},
		ProfilesByKey: map[string]*dneProfile{
			"main": {Bio: "p2", InternalNote: "note-2"},
		},
	}

	for _, layout := range []row2.Layout{row2.Compact2, row2.Fast2} {
		raw := binding.Encode(nil, reflect.ValueOf(want), layout)
		rec := binding.Encoded(row2.Trusted(raw))
		if got := rec.Get(f.secretProp); got != "top-secret" {
			t.Fatalf("layout %v: host Get(secret) = %q, want top-secret", layout, got)
		}
		if got := rec.Child(row2.Step{Key: f.mfaCode}).Get(f.totpProp); got != "totp-1" {
			t.Fatalf("layout %v: host Get(mfa.totp_secret) = %q, want totp-1", layout, got)
		}
		var got dneUser
		if err := binding.TryDecode(raw, reflect.ValueOf(&got).Elem()); err != nil {
			t.Fatalf("layout %v: TryDecode: %v", layout, err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("layout %v: roundtrip mismatch:\ngot  %+v\nwant %+v", layout, got, want)
		}
	}
}

func TestDoNotExposeToEVMGuestsToJSON(t *testing.T) {
	f := newDNEFixture()
	binding := kvo.Bind(reflect.TypeFor[dneUser](), f.userModel)
	mfaBinding := kvo.Bind(reflect.TypeFor[dneMFA](), f.mfaModel)

	src := dneUser{
		Name:    "Alice",
		Secret:  "top-secret",
		MFA:     &dneMFA{TOTPSecret: "totp-1", BackupCode: "bk-1"},
		MFAList: []*dneMFA{{TOTPSecret: "totp-2", BackupCode: "bk-2"}},
		MFAMap:  map[string]*dneMFA{"primary": {TOTPSecret: "totp-3", BackupCode: "bk-3"}},
		Profile: &dneProfile{Bio: "hello", InternalNote: "vip-note"},
		Profiles: []*dneProfile{
			{Bio: "p1", InternalNote: "note-1"},
		},
		ProfilesByKey: map[string]*dneProfile{
			"main": {Bio: "p2", InternalNote: "note-2"},
		},
	}

	mpRaw, err := msgpack.TryEncode(nil, reflect.ValueOf(src))
	if err != nil {
		t.Fatal(err)
	}
	records := map[string]kvo.Record{
		"native":      binding.Record(reflect.ValueOf(&src)),
		"MessagePack": binding.MessagePack(mpRaw),
		"Fast2":       binding.Encoded(row2.Trusted(binding.Encode(nil, reflect.ValueOf(src), row2.Fast2))),
		"Compact2":    binding.Encoded(row2.Trusted(binding.Encode(nil, reflect.ValueOf(src), row2.Compact2))),
	}

	wantFiltered := map[string]any{
		"name":    "Alice",
		"profile": map[string]any{"bio": "hello"},
		"profiles": []any{
			map[string]any{"bio": "p1"},
		},
		"profiles_by_key": map[string]any{
			"main": map[string]any{"bio": "p2"},
		},
	}
	wantFull := map[string]any{
		"name":   "Alice",
		"secret": "top-secret",
		"mfa":    map[string]any{"totp_secret": "totp-1", "backup_code": "bk-1"},
		"mfa_list": []any{
			map[string]any{"totp_secret": "totp-2", "backup_code": "bk-2"},
		},
		"mfa_map": map[string]any{
			"primary": map[string]any{"totp_secret": "totp-3", "backup_code": "bk-3"},
		},
		"profile": map[string]any{"bio": "hello", "internal_note": "vip-note"},
		"profiles": []any{
			map[string]any{"bio": "p1", "internal_note": "note-1"},
		},
		"profiles_by_key": map[string]any{
			"main": map[string]any{"bio": "p2", "internal_note": "note-2"},
		},
	}

	for name, rec := range records {
		t.Run(name, func(t *testing.T) {
			filtered := rec.ToJSON(f.userModel, kvo.JSONOptions{})
			if !reflect.DeepEqual(filtered, wantFiltered) {
				t.Fatalf("default ToJSON mismatch:\ngot  %#v\nwant %#v", filtered, wantFiltered)
			}
			full := rec.ToJSON(f.userModel, kvo.JSONOptions{IncludeUnexposedToEVMGuests: true})
			if !reflect.DeepEqual(full, wantFull) {
				t.Fatalf("full ToJSON mismatch:\ngot  %#v\nwant %#v", full, wantFull)
			}
		})
	}

	// Direct ToJSON on a DoNotExposeToEVMGuests model.
	mfaRec := mfaBinding.Record(reflect.ValueOf(src.MFA))
	if got := mfaRec.ToJSON(f.mfaModel, kvo.JSONOptions{}); len(got) != 0 {
		t.Fatalf("default ToJSON on hidden model = %#v, want empty", got)
	}
	wantMFA := map[string]any{"totp_secret": "totp-1", "backup_code": "bk-1"}
	if got := mfaRec.ToJSON(f.mfaModel, kvo.JSONOptions{IncludeUnexposedToEVMGuests: true}); !reflect.DeepEqual(got, wantMFA) {
		t.Fatalf("full ToJSON on hidden model = %#v, want %#v", got, wantMFA)
	}
}
