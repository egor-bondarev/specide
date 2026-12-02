import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { api, errorText, type User } from "../api/client";
import { Icon } from "./Icon";

export function Login({ onSignedIn }: { onSignedIn: (user: User) => void }) {
  const [login, setLogin] = useState("");
  const [password, setPassword] = useState("");
  const signIn = useMutation({ mutationFn: () => api.login(login.trim(), password), onSuccess: onSignedIn });

  return (
    <div className="app">
      <header className="topbar">
        <div className="brand">
          <Icon name="book" />
          <span>Spec IDE</span>
        </div>
      </header>
      <main className="login">
        <form
          className="login-form"
          onSubmit={(e) => {
            e.preventDefault();
            signIn.mutate();
          }}
        >
          <h1>Вход в Spec IDE</h1>
          <p className="login-hint">Аккаунт создаёт администратор.</p>
          <label htmlFor="login">Логин</label>
          <input
            id="login"
            className="input"
            autoComplete="username"
            autoCapitalize="none"
            spellCheck={false}
            required
            value={login}
            onChange={(e) => setLogin(e.target.value)}
          />
          <label htmlFor="password">Пароль</label>
          <input
            id="password"
            className="input"
            type="password"
            autoComplete="current-password"
            required
            value={password}
            onChange={(e) => setPassword(e.target.value)}
          />
          {signIn.error && (
            <p className="status error" role="alert">
              {errorText(signIn.error)}
            </p>
          )}
          <button className="btn primary" type="submit" disabled={signIn.isPending}>
            {signIn.isPending ? "Вход…" : "Войти"}
          </button>
        </form>
      </main>
    </div>
  );
}
