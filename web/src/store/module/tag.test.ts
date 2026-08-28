/**
 * Verification #7 — Frontend error handling (store unit test).
 *
 * Verifies checklist item 5: tagStore.renameTag must not dispatch renameTagAction
 * or call fetchTags when tagServiceClient.renameTag() throws.
 *
 * The function body in tag.ts is:
 *   await tagServiceClient.renameTag(...)   ← throws here
 *   store.dispatch(renameTagAction(...))     ← must be skipped
 *   await fetchTags()                        ← must be skipped
 *
 * A rejected await immediately propagates the error, bypassing subsequent
 * statements.  We verify this by mocking the API client to reject, then
 * asserting that store.dispatch and tagServiceClient.listTags are never called.
 */
import { renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { tagServiceClient } from "@/grpcweb";
import { useTagStore } from "./tag";

// ---------------------------------------------------------------------------
// Module mocks
// vi.hoisted ensures mockDispatch is available inside the vi.mock factory,
// because vi.mock calls are hoisted to the top of the compiled output.
// ---------------------------------------------------------------------------

const { mockDispatch } = vi.hoisted(() => ({ mockDispatch: vi.fn() }));

vi.mock("@/grpcweb", () => ({
  tagServiceClient: {
    renameTag: vi.fn(),
    listTags: vi.fn().mockResolvedValue({ tags: [] }),
    upsertTag: vi.fn(),
    deleteTag: vi.fn(),
  },
}));

// Mock the Redux store (imported as ".." from tag.ts = src/store/index.ts).
vi.mock("..", () => ({
  default: {
    dispatch: mockDispatch,
    getState: vi.fn(() => ({ tag: { tags: [] } })),
  },
  useAppSelector: vi.fn((selector: (s: any) => any) => selector({ tag: { tags: [] } })),
}));

vi.mock("@/hooks/useCurrentUser", () => ({
  default: () => ({ name: "users/test", id: 1 }),
}));

// ---------------------------------------------------------------------------
// Tests
// ---------------------------------------------------------------------------

describe("useTagStore.renameTag — throw propagation (Verification #7 item 5)", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it("propagates the rejection from tagServiceClient.renameTag", async () => {
    vi.mocked(tagServiceClient.renameTag).mockRejectedValue({ message: "server error" });

    const { result } = renderHook(() => useTagStore());
    await expect(result.current.renameTag("work", "tasks")).rejects.toMatchObject({ message: "server error" });
  });

  it("does not call store.dispatch when tagServiceClient.renameTag throws", async () => {
    vi.mocked(tagServiceClient.renameTag).mockRejectedValue({ message: "server error" });

    const { result } = renderHook(() => useTagStore());
    await result.current.renameTag("work", "tasks").catch(() => {
      /* expected */
    });

    expect(mockDispatch).not.toHaveBeenCalled();
  });

  it("does not call tagServiceClient.listTags (fetchTags) when renameTag throws", async () => {
    vi.mocked(tagServiceClient.renameTag).mockRejectedValue({ message: "server error" });

    const { result } = renderHook(() => useTagStore());
    await result.current.renameTag("work", "tasks").catch(() => {
      /* expected */
    });

    expect(tagServiceClient.listTags).not.toHaveBeenCalled();
  });
});
