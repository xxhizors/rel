package service

import (
	"testing"

	. "github.com/petergtz/pegomock/v4"

	"rel/knowledge/domain"
	"rel/pkg/lib"
)

func narrated(id string, version int, status domain.VersionStatus, words string) *domain.CardVersion {
	v := textCard(id, version, status, "u1")
	v.Narration = words
	return v
}

func audioAsset(id, by string) *domain.MediaAsset {
	return &domain.MediaAsset{ID: id, Type: domain.MediaAudio, UploadedBy: by}
}

func TestSetCardAudioRecordsAPublishedNarration(t *testing.T) {
	e := newEnv(t)
	e.stubCard("c1", "u1", narrated("c1", 1, domain.StatusPublished, "A model on its own only writes text."))
	When(e.assets.Get(anyCtx(), Eq("a1"))).ThenReturn(audioAsset("a1", "u1"), ok())
	When(e.audio.Save(anyCtx(), Any[*domain.CardAudio]())).ThenReturn(ok())

	got, cerr := NewAudioService(e.deps).SetCardAudio(e.ctx, &SetCardAudioRequest{CardID: "c1", Version: 1, Voice: "macos-say:Samantha", AssetID: "a1", DurationMs: 4200})
	requireOK(t, cerr)

	want := domain.NarrationHash("A model on its own only writes text.")
	if got.ID != "c1:v1:macos-say:Samantha" || got.NarrationHash != want || got.CreatedBy != "u1" || got.CreatedAt != now {
		t.Fatalf("audio = %+v", got)
	}
	e.audio.VerifyWasCalledOnce().Save(anyCtx(), Any[*domain.CardAudio]())
}

func TestSetCardAudioRefused(t *testing.T) {
	cases := map[string]struct {
		version *domain.CardVersion
		author  string
		asset   *domain.MediaAsset
		code    lib.ErrorCode
		mention string
	}{
		"a draft's narration":   {narrated("c1", 1, domain.StatusDraft, "Words."), "u1", audioAsset("a1", "u1"), lib.ErrorCodeInvalidRequest, "published"},
		"no narration":          {narrated("c1", 1, domain.StatusPublished, ""), "u1", audioAsset("a1", "u1"), lib.ErrorCodeInvalidRequest, "no narration"},
		"another author's card": {narrated("c1", 1, domain.StatusPublished, "Words."), "u2", audioAsset("a1", "u1"), lib.ErrorCodeForbidden, "another author"},
		"not audio":             {narrated("c1", 1, domain.StatusPublished, "Words."), "u1", &domain.MediaAsset{ID: "a1", Type: domain.MediaImage, UploadedBy: "u1"}, lib.ErrorCodeInvalidRequest, "not audio"},
		"someone else's file":   {narrated("c1", 1, domain.StatusPublished, "Words."), "u1", audioAsset("a1", "u2"), lib.ErrorCodeForbidden, "someone else"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.stubCard("c1", c.author, c.version)
			When(e.assets.Get(anyCtx(), Eq("a1"))).ThenReturn(c.asset, ok())
			_, cerr := NewAudioService(e.deps).SetCardAudio(e.ctx, &SetCardAudioRequest{CardID: "c1", Version: 1, Voice: "v", AssetID: "a1", DurationMs: 1000})
			requireCode(t, cerr, c.code)
			requireContains(t, cerr, c.mention)
			e.audio.VerifyWasCalled(Never()).Save(anyCtx(), Any[*domain.CardAudio]())
		})
	}
}

func TestPublishedDeckPlaysOnlyCurrentRecordings(t *testing.T) {
	e := newEnv(t)
	c1 := narrated("c1", 2, domain.StatusPublished, "Current words.")
	c2 := narrated("c2", 1, domain.StatusPublished, "Edited words.")
	c3 := textCard("c3", 1, domain.StatusPublished, "u1") // no narration
	rec := func(card string, version int, words string, at int64) *domain.CardAudio {
		return &domain.CardAudio{CardID: card, Version: version, Voice: "v", NarrationHash: domain.NarrationHash(words), AssetID: card + "-" + words, CreatedAt: at}
	}
	When(e.audio.ListForCards(anyCtx(), Any[[]domain.CardRef]())).ThenReturn([]*domain.CardAudio{
		rec("c1", 2, "Current words.", 10),
		rec("c1", 2, "Current words.", 20), // a newer recording wins
		rec("c2", 1, "Old words.", 30),      // stale: the words changed
	}, ok())

	got, cerr := NewReadingService(e.deps).currentAudio(e.ctx, []*domain.CardVersion{c1, c2, c3})
	requireOK(t, cerr)
	if len(got) != 1 || got[0].CardID != "c1" || got[0].CreatedAt != 20 {
		t.Fatalf("audio = %+v", got)
	}
}
