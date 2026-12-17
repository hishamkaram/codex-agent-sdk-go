package codex

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

// Reduced from the stable Codex 0.175.0 NullableGetAccountRateLimitsParams schema.
const rateLimitsPeerSchema = `{
    "anyOf":[{"$ref":"#/definitions/GetAccountRateLimitsParams"},{"type":"null"}],
    "definitions":{"GetAccountRateLimitsParams":{
        "type":"object","properties":{"threadId":{"type":["string","null"]}}
    }}
}`

func generateRateLimitsPeerSchema(dir, out string) error {
	data, err := os.ReadFile(filepath.Join(dir, "rate-limits-schema.json"))
	if err != nil {
		return err
	}
	if err := appendPeerLog(filepath.Join(dir, "schema-calls"), "stable\n"); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(dir, "slow-rate-schema")); err == nil {
		// Model schema generation under load beyond the five-second discovery budget.
		time.Sleep(6 * time.Second)
	} else if !os.IsNotExist(err) {
		return err
	}
	v2 := filepath.Join(out, "v2")
	if err := os.MkdirAll(v2, 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(v2, "NullableGetAccountRateLimitsParams.json"), data, 0o600)
}

func replyRateLimitsPeer(frame turnProgramPeerRequest) error {
	switch frame.Params.ThreadID {
	case "missing":
		_, err := fmt.Fprintf(os.Stdout, `{"id":%d,"error":{"code":-32600,"message":"thread not found"}}
`, frame.ID)
		return err
	case "t1":
		_, err := fmt.Fprintf(os.Stdout, `{"id":%d,"result":{"rateLimits":{"limitId":"fixture-provider","limitName":"Fixture","primary":null,"secondary":null,"individualLimit":{"unit":"usd","limit":"100.00","used":"100.00","remainingPercent":0,"resetsAt":1798761600},"spendControlReached":true},"rateLimitsByLimitId":null,"ordinaryUsageAllowed":null,"accountId":null}}
`, frame.ID)
		return err
	default:
		_, err := fmt.Fprintf(os.Stdout, `{"id":%d,"result":{"rateLimits":{"limitId":"default","primary":{"usedPercent":42}}}}
`, frame.ID)
		return err
	}
}

func connectRateLimitsPeer(t *testing.T, schema string) (*Client, turnProgramFixture) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("running executable proof requires Linux /proc")
	}
	fixture := writeTurnProgramCLI(t, turnProgramSchema)
	if err := os.WriteFile(filepath.Join(filepath.Dir(fixture.executable), "rate-limits-schema.json"), []byte(schema), 0o600); err != nil {
		t.Fatal(err)
	}
	c, _ := connectTurnProgramFixture(t, approvedPlanCLIOptions(fixture, false))
	return c, fixture
}

func TestReadRateLimitsForThreadWireAndErrors(t *testing.T) {
	t.Parallel()
	c, fixture := connectRateLimitsPeer(t, rateLimitsPeerSchema)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	ordinary, readErr := c.ReadRateLimits(ctx)
	if readErr != nil || ordinary.RateLimits == nil || ordinary.RateLimits.Primary == nil || ordinary.RateLimits.Primary.UsedPercent != 42 {
		t.Fatalf("legacy read: %v", readErr)
	}
	for _, id := range []string{"", " \t", string([]byte{0xff})} {
		if got, err := c.ReadRateLimitsForThread(ctx, id); got != nil || err == nil || !strings.Contains(err.Error(), "threadID") {
			t.Fatalf("invalid ID returned %v", err)
		}
	}
	if _, err := os.Stat(fixture.probes); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("default or invalid read probed the CLI")
	}

	scoped, err := c.ReadRateLimitsForThread(ctx, "t1")
	if err != nil || scoped.RateLimits == nil || scoped.RateLimits.IndividualLimit == nil ||
		scoped.RateLimits.IndividualLimit.Used != "100.00" || scoped.RateLimits.SpendControlReached == nil ||
		!*scoped.RateLimits.SpendControlReached || scoped.OrdinaryUsageAllowed != nil || scoped.AccountID != nil {
		t.Fatalf("thread provider snapshot: %v", err)
	}
	var rpcErr *types.RPCError
	if got, err := c.ReadRateLimitsForThread(ctx, "missing"); got != nil || !errors.As(err, &rpcErr) || rpcErr.Code != -32600 {
		t.Fatalf("missing thread: %v", err)
	}
	canceled, stop := context.WithCancel(ctx)
	stop()
	if got, err := c.ReadRateLimitsForThread(canceled, "t1"); got != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled read: %v", err)
	}
	calls := approvedPlanPeerCalls(t, fixture, "account/rateLimits/read")
	if len(calls) != 3 || string(calls[0]) != "{}" || string(calls[1]) != `{"threadId":"t1"}` || string(calls[2]) != `{"threadId":"missing"}` {
		t.Fatalf("unexpected requests or fallback: %s", calls)
	}
	if probes, err := os.ReadFile(fixture.probes); err != nil || string(probes) != "stable\n" {
		t.Fatalf("expected one stable schema proof, got %q, %v", probes, err)
	}
	if err := c.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ReadRateLimitsForThread(ctx, "t1"); !errors.Is(err, types.ErrClientClosed) {
		t.Fatalf("closed read: %v", err)
	}
}

func TestReadRateLimitsForThreadRequiresScopeProof(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, from, to string }{
		{"older peer", `"threadId"`, `"other"`},
		{"incompatible type", `"string"`, `"boolean"`},
		{"detached definition", `#/definitions/GetAccountRateLimitsParams`, `#/definitions/Other`},
		{"new required option", `"properties"`, `"required":["future"],"properties"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			schema := strings.Replace(rateLimitsPeerSchema, tc.from, tc.to, 1)
			c, fixture := connectRateLimitsPeer(t, schema)
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			if got, err := c.ReadRateLimitsForThread(ctx, "t1"); got != nil || !errors.Is(err, ErrRuntimeControlsUnsupported) {
				t.Fatalf("unproved scope: %v", err)
			}
			if calls := approvedPlanPeerCalls(t, fixture, "account/rateLimits/read"); len(calls) != 0 {
				t.Fatalf("sent unproved request or fallback: %s", calls)
			}
		})
	}
}

func TestReadRateLimitsForThreadSlowProof(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		want error
	}{
		{"schema takes longer than discovery", nil},
		{"earlier caller deadline", context.DeadlineExceeded},
		{"caller cancellation", context.Canceled},
		{"client close", types.ErrClientClosed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c, fixture := connectRateLimitsPeer(t, rateLimitsPeerSchema)
			slow := filepath.Join(filepath.Dir(fixture.executable), "slow-rate-schema")
			if err := os.WriteFile(slow, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			watchdog, stop := context.WithTimeout(t.Context(), 15*time.Second)
			defer stop()
			ctx, cancel := context.WithCancel(watchdog)
			defer cancel()
			if errors.Is(tc.want, context.DeadlineExceeded) {
				var deadlineCancel context.CancelFunc
				ctx, deadlineCancel = context.WithTimeout(ctx, 2*time.Second)
				defer deadlineCancel()
			}
			result := make(chan error, 1)
			go func() {
				response, err := c.ReadRateLimitsForThread(ctx, "t1")
				if err == nil && (response == nil || response.RateLimits == nil || response.RateLimits.LimitID != "fixture-provider") {
					err = errors.New("missing scoped snapshot")
				}
				result <- err
			}()
			waitForSchemaProbe(t, watchdog, fixture.probes, "stable")
			switch {
			case errors.Is(tc.want, context.Canceled):
				cancel()
			case errors.Is(tc.want, types.ErrClientClosed):
				if err := c.Close(watchdog); err != nil {
					t.Fatal(err)
				}
			}
			select {
			case err := <-result:
				if !errors.Is(err, tc.want) {
					t.Fatalf("slow proof error: got %v, want %v", err, tc.want)
				}
			case <-watchdog.Done():
				t.Fatal("slow proof did not return")
			}
			calls := approvedPlanPeerCalls(t, fixture, "account/rateLimits/read")
			if tc.want == nil {
				if len(calls) != 1 || string(calls[0]) != "{\"threadId\":\"t1\"}" {
					t.Fatalf("unexpected scoped read: %s", calls)
				}
				return
			}
			if len(calls) != 0 {
				t.Fatalf("read despite interrupted proof: %s", calls)
			}
			if errors.Is(tc.want, types.ErrClientClosed) {
				return
			}
			if err := os.Remove(slow); err != nil {
				t.Fatal(err)
			}
			if _, err := c.ReadRateLimitsForThread(watchdog, "t1"); err != nil {
				t.Fatalf("fresh proof after interruption: %v", err)
			}
			if probes := readSchemaProbeCount(t, fixture.probes, "stable"); probes != 2 {
				t.Fatalf("interrupted proof cached, got %d probes", probes)
			}
		})
	}
}
