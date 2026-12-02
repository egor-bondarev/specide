import { describe, expect, test } from "vitest";
import { ApiRequestError, errorText, type ApiError } from "./client";

describe("errorText", () => {
  const codes: ApiError["code"][] = [
    "INVALID_REQUEST",
    "UNSUPPORTED_MEDIA_TYPE",
    "INVALID_CREDENTIALS",
    "UNAUTHENTICATED",
    "INVALID_BRANCH",
    "INVALID_PATH",
    "BRANCH_NOT_FOUND",
    "FILE_NOT_FOUND",
    "UNSUPPORTED_FILE",
    "INTERNAL",
  ];

  test.each(codes)("%s has a Russian message, not the server text", (code) => {
    const text = errorText(new ApiRequestError(400, { code, message: "raw server message" }));
    expect(text).not.toContain("raw server message");
    expect(text).toMatch(/[а-яё]/i);
  });

  test("unknown code from a newer server falls back to a generic message", () => {
    const text = errorText(new ApiRequestError(500, { code: "SOMETHING_NEW" as ApiError["code"], message: "x" }));
    expect(text).toBe("Ошибка сервера. Попробуйте ещё раз.");
  });

  test("network failure", () => {
    expect(errorText(new TypeError("Failed to fetch"))).toBe("Сервер недоступен. Проверьте соединение.");
  });
});
