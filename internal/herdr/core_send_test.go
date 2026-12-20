package herdr

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestCoreSendAsksOnceWithoutForceOrCaller(t *testing.T) {
	core, path := newTestCore(t)
	client := NewCoreClient(path, discardLogger())
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	// A core without terminal.send is asked nothing.
	if _, err := client.Send(ctx, "t1", "text", StatusIdle); !errors.Is(err, ErrSendUnsupported) || MutationMayHaveRun(err) {
		t.Fatalf("unsupported = %v", err)
	}
	core.set(func(core *testCore) {
		core.hello["methods"] = append(core.hello["methods"].([]string), "terminal.send")
	})
	// Cores before 0.1.20 offer it, but type a held text after the caller gave up.
	for _, version := range []string{"0.1.15", "0.1.19", "0.1.20-rc.1", "dev"} {
		core.set(func(core *testCore) {
			core.hello["version"] = version
			core.requests = nil
		})
		if _, err := client.Send(ctx, "t1", "text", StatusIdle); !errors.Is(err, ErrSendTooOld) || MutationMayHaveRun(err) {
			t.Fatalf("%s = %v", version, err)
		}
		if got := strings.Join(core.methods(), "\n"); got != `hello {"framed":true,"generation":1}` {
			t.Fatalf("%s was asked %s", version, got)
		}
	}
	core.set(func(core *testCore) {
		core.hello["version"] = "0.1.20"
		core.requests = nil
	})
	for _, status := range []Status{StatusIdle, StatusWorking, ""} {
		if typedAt, err := client.Send(ctx, "t1", "one\ntwo", status); err != nil || typedAt != StatusWorking {
			t.Fatalf("send while %q = %q, %v", status, typedAt, err)
		}
	}
	want := `hello {"framed":true,"generation":1}
terminal.send {"if":"idle","terminal":"t1","text":"one\ntwo"}
hello {"framed":true,"generation":1}
terminal.send {"if":"working","terminal":"t1","text":"one\ntwo"}
hello {"framed":true,"generation":1}
terminal.send {"terminal":"t1","text":"one\ntwo"}`
	if got := strings.Join(core.methods(), "\n"); got != want {
		t.Fatalf("requests = %s", got)
	}
	for _, wrong := range []struct {
		address string
		status  Status
	}{{"", StatusIdle}, {"other/t1", StatusIdle}, {"t1", StatusDone}, {"t1", StatusBlocked}} {
		if _, err := client.Send(ctx, wrong.address, "text", wrong.status); err == nil || MutationMayHaveRun(err) {
			t.Errorf("%+v = %v", wrong, err)
		}
	}
}

func TestCoreSendSaysWhetherTheTextMayHaveBeenTyped(t *testing.T) {
	core, path := newTestCore(t)
	core.set(func(core *testCore) {
		core.hello["methods"] = append(core.hello["methods"].([]string), "terminal.send")
		core.hello["version"] = "0.1.23"
	})
	client := NewCoreClient(path, discardLogger())
	for kind, typed := range map[string]bool{"blocked": false, "status_mismatch": false, "not_found": false, "finished": false, "some_new_error": true} {
		core.set(func(core *testCore) { core.send = kind })
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		_, err := client.Send(ctx, "t1", "text", StatusIdle)
		cancel()
		var refused *APIError
		if MutationMayHaveRun(err) != typed || !errors.As(err, &refused) || refused.Code != kind {
			t.Errorf("%s = %v, may have run %v", kind, err, MutationMayHaveRun(err))
		}
	}
	// Somebody is typing there: core doesn't answer, and the wait ends with ctx.
	// Core then says that it typed nothing, unless it did already.
	for name, end := range map[string]func(context.Context) (context.Context, context.CancelFunc){
		"time is up": func(ctx context.Context) (context.Context, context.CancelFunc) {
			return context.WithTimeout(ctx, 50*time.Millisecond)
		},
		"stopped": func(ctx context.Context) (context.Context, context.CancelFunc) {
			ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			time.AfterFunc(50*time.Millisecond, cancel)
			return ctx, cancel
		},
	} {
		for send, typed := range map[string]bool{"waits": false, "typed": true} {
			core.set(func(core *testCore) { core.send = send })
			ctx, cancel := end(context.Background())
			started := time.Now()
			_, err := client.Send(ctx, "t1", "text", StatusIdle)
			cancel()
			var refused *APIError
			if MutationMayHaveRun(err) != typed || !typed && (!errors.As(err, &refused) || refused.Code != SendCancelled) || time.Since(started) > 5*time.Second {
				t.Errorf("%s, %s = %v after %v", name, send, err, time.Since(started))
			}
		}
	}
	if _, err := NewCoreClient(path+"-gone", discardLogger()).Send(context.Background(), "t1", "text", StatusIdle); err == nil || MutationMayHaveRun(err) {
		t.Errorf("no core = %v", err)
	}
}
