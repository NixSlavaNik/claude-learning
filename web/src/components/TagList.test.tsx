/**
 * Verification #7 — Frontend error handling (component tests).
 *
 * Tests the error path in TagItemContainer.handleRenameConfirm:
 *   - toast.error is called with the server error message when present
 *   - toast.error falls back to "Failed to rename tag" when message is absent
 *   - isRenaming is always reset to false after an error (input is dismissed)
 */
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { toast } from "react-hot-toast";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { TagItemContainer } from "./TagList";
import type { TagItemContainerProps } from "./TagList";

// ---------------------------------------------------------------------------
// Module mocks
// ---------------------------------------------------------------------------

// Replace store hooks with simple spies — no Redux provider needed.
const mockRenameTag = vi.fn();

vi.mock("@/store/module", () => ({
  useTagStore: () => ({
    state: { tags: [] },
    renameTag: mockRenameTag,
    fetchTags: vi.fn(),
    upsertTag: vi.fn(),
    deleteTag: vi.fn(),
    getState: vi.fn(),
  }),
  useFilterStore: () => ({
    state: { tag: undefined },
    setTagFilter: vi.fn(),
    setFilter: vi.fn(),
    clearFilter: vi.fn(),
  }),
}));

// Spy on toast.error / toast.success.
vi.mock("react-hot-toast", () => ({
  toast: { error: vi.fn(), success: vi.fn() },
}));

// Replace lucide-react SVG icons with minimal stubs so button roles work.
vi.mock("./Icon", () => ({
  default: {
    Hash: () => <span />,
    Pencil: () => <span />,
    Check: () => <span />,
    X: () => <span />,
    ChevronRight: () => <span />,
    Plus: () => <span />,
  },
}));

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

const leafTag: TagItemContainerProps["tag"] = { key: "work", text: "work", subTags: [] };

/** Renders the component, enters rename mode, and types a new name. */
async function enterRenameMode(newName: string) {
  render(<TagItemContainer tag={leafTag} tagQuery={undefined} />);

  // In the non-rename state a leaf tag has exactly one button: the pencil.
  fireEvent.click(screen.getByRole("button"));

  // The rename input is now visible; set a value different from tag.text.
  const input = screen.getByRole("textbox");
  fireEvent.change(input, { target: { value: newName } });
  return input;
}

/** Clicks the confirm (check) button — first button in rename state. */
function clickConfirm() {
  // In rename state: [check, cancel].
  fireEvent.click(screen.getAllByRole("button")[0]);
}

// ---------------------------------------------------------------------------
// Tests
// ---------------------------------------------------------------------------

describe("TagItemContainer — rename error handling (Verification #7)", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it("calls toast.error with the server error message when renameTag rejects with a message", async () => {
    mockRenameTag.mockRejectedValue({ message: "server unavailable" });
    await enterRenameMode("tasks");
    clickConfirm();

    await waitFor(() => {
      expect(toast.error).toHaveBeenCalledWith("server unavailable");
    });
  });

  it("calls toast.error with fallback text when the rejected error has no message field", async () => {
    mockRenameTag.mockRejectedValue({}); // no .message
    await enterRenameMode("tasks");
    clickConfirm();

    await waitFor(() => {
      expect(toast.error).toHaveBeenCalledWith("Failed to rename tag");
    });
  });

  it("resets isRenaming to false after an error so the inline input is dismissed", async () => {
    mockRenameTag.mockRejectedValue({ message: "error" });
    await enterRenameMode("tasks");
    clickConfirm();

    // Wait for the async handler to complete and isRenaming to become false.
    await waitFor(() => {
      expect(screen.queryByRole("textbox")).not.toBeInTheDocument();
    });

    // The pencil button (non-rename state) should be back.
    expect(screen.getByRole("button")).toBeInTheDocument();
  });
});
