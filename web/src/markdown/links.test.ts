import { describe, expect, test } from "vitest";
import { resolveLink } from "./links";

const current = "specs/payments/refunds.md";

describe("resolveLink", () => {
  test.each([
    ["sibling", "limits.md", { kind: "spec", path: "specs/payments/limits.md", hash: "" }],
    ["dot sibling", "./limits.md", { kind: "spec", path: "specs/payments/limits.md", hash: "" }],
    ["parent folder", "../onboarding/kyc.md", { kind: "spec", path: "specs/onboarding/kyc.md", hash: "" }],
    ["repo root", "/README.md", { kind: "spec", path: "README.md", hash: "" }],
    ["with heading", "limits.md#лимиты", { kind: "spec", path: "specs/payments/limits.md", hash: "лимиты" }],
    ["percent-encoded", "%D0%BB%D0%B8%D0%BC%D0%B8%D1%82%D1%8B.md", { kind: "spec", path: "specs/payments/лимиты.md", hash: "" }],
    ["with query", "limits.md?plain=1", { kind: "spec", path: "specs/payments/limits.md", hash: "" }],
    ["uppercase extension", "NOTES.MD", { kind: "spec", path: "specs/payments/NOTES.MD", hash: "" }],
    ["anchor", "#ошибки", { kind: "anchor", hash: "ошибки" }],
    ["https", "https://example.com/a", { kind: "external", href: "https://example.com/a" }],
    ["http", "http://example.com", { kind: "external", href: "http://example.com" }],
    ["mailto", "mailto:team@example.com", { kind: "external", href: "mailto:team@example.com" }],
    ["protocol-relative", "//example.com/x", { kind: "external", href: "https://example.com/x" }],
  ])("%s", (_, href, want) => {
    expect(resolveLink(href, current)).toEqual(want);
  });

  test.each([
    ["javascript", "javascript:alert(1)"],
    ["javascript mixed case and spaces", "  JaVaScRiPt:alert(1)"],
    ["data", "data:text/html,<script>alert(1)</script>"],
    ["vbscript", "vbscript:msgbox(1)"],
    ["file", "file:///etc/passwd"],
    ["escapes repository", "../../../../etc/passwd.md"],
    ["not markdown", "diagram.png"],
    ["folder", "../onboarding/"],
    ["empty", ""],
    ["malformed encoding", "%E0%A4%A.md"],
  ])("blocks %s", (_, href) => {
    expect(resolveLink(href, current).kind).toBe("blocked");
  });

  test("file in repository root resolves siblings at root", () => {
    expect(resolveLink("CHANGELOG.md", "README.md")).toEqual({ kind: "spec", path: "CHANGELOG.md", hash: "" });
  });
});
