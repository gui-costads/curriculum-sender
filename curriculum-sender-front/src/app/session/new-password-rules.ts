import { SchemaPathTree, required, validate } from '@angular/forms/signals';

/** Same limit as the API (account.CheckPassword), in characters, not bytes. */
const MIN_PASSWORD = 12;

/**
 * The rules for choosing a password. It is written twice: a typo would lock
 * the person out of their own account.
 */
export function newPasswordRules(f: SchemaPathTree<{ password: string; repeated: string }>): void {
  required(f.password, { message: 'Escolha uma senha.' });
  validate(f.password, ({ value }) =>
    value() && [...value()].length < MIN_PASSWORD
      ? { kind: 'short', message: `A senha precisa ter pelo menos ${MIN_PASSWORD} caracteres.` }
      : undefined,
  );
  validate(f.repeated, ({ value, valueOf }) =>
    value() !== valueOf(f.password)
      ? { kind: 'different', message: 'As duas senhas não são iguais.' }
      : undefined,
  );
}
