'use client';

import { useEffect, useRef, type ReactNode } from 'react';

export function WorkbenchDropdown({
  className,
  label,
  trigger,
  disabled,
  children,
}: {
  className: string;
  label: string;
  trigger: ReactNode;
  disabled?: boolean;
  children: (close: () => void) => ReactNode;
}) {
  const details = useRef<HTMLDetailsElement>(null);
  const summary = useRef<HTMLElement>(null);

  function close() {
    if (details.current) details.current.open = false;
    summary.current?.focus();
  }

  useEffect(() => {
    const dismiss = (event: PointerEvent) => {
      const element = details.current;
      if (element?.open && !element.contains(event.target as Node))
        element.open = false;
    };
    document.addEventListener('pointerdown', dismiss);
    return () => document.removeEventListener('pointerdown', dismiss);
  }, []);

  useEffect(() => {
    if (disabled && details.current) details.current.open = false;
  }, [disabled]);

  return (
    <details
      ref={details}
      className={'workbench-dropdown ' + className}
      onBlur={(event) => {
        if (
          details.current?.open &&
          !event.currentTarget.contains(event.relatedTarget)
        )
          details.current.open = false;
      }}
      onKeyDown={(event) => {
        if (event.key === 'Escape' && details.current?.open) {
          event.preventDefault();
          close();
        }
      }}
    >
      <summary
        ref={summary}
        aria-label={label}
        aria-disabled={disabled || undefined}
        onClick={(event) => {
          if (disabled) event.preventDefault();
        }}
      >
        {trigger}
      </summary>
      <div className="workbench-options">{children(close)}</div>
    </details>
  );
}
