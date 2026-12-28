const names: Record<string, string> = {
  sign_in_failed: 'Senha errada',
  password_accepted: 'Senha certa, sem o código depois',
  code_failed: 'Código errado',
  signed_in: 'Entrada',
  signed_out: 'Saída',
  password_reset: 'Senha trocada pelo link de recuperação',
  password_changed: 'Senha trocada',
  second_factor_changed: 'Aplicativo autenticador trocado',
  recovery_codes_changed: 'Códigos de recuperação refeitos',
  sessions_ended: 'Outras sessões encerradas',
};

/** An entry of the security log in words; a kind we do not know stays as it is. */
export function describeEvent(kind: string): string {
  return names[kind] ?? kind;
}
