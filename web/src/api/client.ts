// Typed API client. Request and response types come from api/openapi.yaml
// (pnpm generate), so a contract change shows up here as a type error.

import createClient from "openapi-fetch";
import type { components, paths } from "./schema.gen";

export type BranchList = components["schemas"]["BranchList"];
export type FileList = components["schemas"]["FileList"];
export type FileContent = components["schemas"]["FileContent"];
export type ApiError = components["schemas"]["Error"];
export type User = components["schemas"]["User"];
export type Status = components["schemas"]["Status"];

const client = createClient<paths>({ baseUrl: "" });

/** ApiRequestError carries the JSON error body returned by the server. */
export class ApiRequestError extends Error {
  constructor(
    readonly status: number,
    readonly body: ApiError,
  ) {
    super(body.message);
  }
}

const messages: Record<ApiError["code"], string> = {
  INVALID_REQUEST: "Некорректный запрос.",
  UNSUPPORTED_MEDIA_TYPE: "Некорректный запрос.",
  INVALID_CREDENTIALS: "Неверный логин или пароль.",
  UNAUTHENTICATED: "Сессия закончилась. Войдите снова.",
  FORBIDDEN: "Править файлы может только редактор.",
  INVALID_BRANCH: "Некорректное имя ветки.",
  INVALID_PATH: "Некорректный путь к файлу.",
  BRANCH_NOT_FOUND: "Такой ветки нет в репозитории.",
  FILE_NOT_FOUND: "Этого файла нет в выбранной ветке.",
  UNSUPPORTED_FILE: "Этот файл нельзя открыть: поддерживаются .md-файлы в UTF-8 размером до 5 МБ.",
  INVALID_COMMIT: "Коммиту нужны сообщение и хотя бы один файл.",
  FILE_CHANGED: "Файл уже сохранён в другой вкладке. Скопируйте свои правки и обновите страницу.",
  BRANCH_EXISTS: "Ветка с таким именем уже есть. Выберите её в списке или придумайте другое имя.",
  PUSH_REJECTED: "В ветке на сервере есть коммиты, которых у вас нет. Нажмите «Получить», затем отправьте снова.",
  PUSH_DENIED: "Сервер репозитория не принял ветку: она защищена или её отклонила проверка на сервере. Создайте свою ветку и отправьте её.",
  UNCOMMITTED_CHANGES: "Получить изменения можно только без правок вне коммита. Сделайте коммит или откатите их.",
  PULL_CONFLICT: "Ваши коммиты и изменения коллег правят одни и те же строки. Получение отменено, всё осталось как было; в Spec IDE такой конфликт пока не решить.",
  REMOTE_UNAVAILABLE: "Не удалось связаться с репозиторием. Попробуйте позже или сообщите администратору.",
  SWITCH_CONFLICT: "Ветку не открыть: она меняет файлы, в которых есть ваши правки без коммита. Сделайте коммит или откатите их.",
  INTERNAL: "Ошибка сервера. Попробуйте ещё раз.",
};

/** errorText turns any thrown error into a message for the analyst. */
export function errorText(error: unknown): string {
  if (error instanceof ApiRequestError) {
    const text = messages[error.body.code] ?? messages.INTERNAL;
    return error.body.files?.length ? `${text} Файлы: ${error.body.files.join(", ")}.` : text;
  }
  return "Сервер недоступен. Проверьте соединение.";
}

function unwrap<T>(result: { data?: T; error?: unknown; response: Response }): T {
  if (result.data !== undefined) return result.data;
  const body = (result.error ?? { code: "INTERNAL", message: result.response.statusText }) as ApiError;
  throw new ApiRequestError(result.response.status, body);
}

export const api = {
  /** me returns null when there is no session: the app then shows the login screen. */
  me: async (): Promise<User | null> => {
    const result = await client.GET("/api/me");
    return result.response.status === 401 ? null : unwrap(result);
  },
  login: async (login: string, password: string) =>
    unwrap(await client.POST("/api/login", { body: { login, password } })),
  logout: async () => {
    // Writes must be JSON (CSRF protection), even without a body.
    const result = await client.POST("/api/logout", { headers: { "Content-Type": "application/json" } });
    if (!result.response.ok) unwrap(result);
  },
  listBranches: async () => unwrap(await client.GET("/api/branches")),
  listFiles: async (branch: string) => unwrap(await client.GET("/api/files", { params: { query: { branch } } })),
  /** getFile with ref "HEAD" reads the last commit, the base of a diff. */
  getFile: async (branch: string, path: string, ref?: "HEAD") =>
    unwrap(await client.GET("/api/file", { params: { query: { branch, path, ref } } })),
  status: async () => unwrap(await client.GET("/api/status")),
  saveFile: async (path: string, content: string, baseBlob: string) =>
    unwrap(await client.PUT("/api/file", { params: { query: { path } }, body: { content, baseBlob } })),
  commit: async (message: string, files: { path: string; blob: string }[]) =>
    unwrap(await client.POST("/api/commit", { body: { message, files } })),
  createBranch: async (name: string) => unwrap(await client.POST("/api/branches", { body: { name } })),
  switchBranch: async (name: string) => unwrap(await client.POST("/api/branches/switch", { body: { name } })),
  // Writes must be JSON (CSRF protection), even without a body.
  fetchRemote: async () => unwrap(await client.POST("/api/fetch", { headers: { "Content-Type": "application/json" } })),
  push: async () => unwrap(await client.POST("/api/push", { headers: { "Content-Type": "application/json" } })),
  pull: async () => unwrap(await client.POST("/api/pull", { headers: { "Content-Type": "application/json" } })),
  restoreFile: async (path: string) =>
    unwrap(
      await client.POST("/api/file/restore", {
        params: { query: { path } },
        headers: { "Content-Type": "application/json" },
      }),
    ),
};
