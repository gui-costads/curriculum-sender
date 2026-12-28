import { LlmUsage, MonthlyUsage, MonthlyUsageList } from '../api/api.models';

/** The smallest amount shown with 4 decimals: $0.0001 = 100 millionths. */
const SMALLEST = 100;

const dollars = (fractionDigits: { min: number; max: number }) =>
  new Intl.NumberFormat('pt-BR', {
    style: 'currency',
    currency: 'USD',
    minimumFractionDigits: fractionDigits.min,
    maximumFractionDigits: fractionDigits.max,
  });
const cents = dollars({ min: 2, max: 2 });
const fractions = dollars({ min: 2, max: 4 }); // one generation costs fractions of a cent
const count = new Intl.NumberFormat('pt-BR');

/** Millionths of a dollar (as the API stores them) → "US$ 0,0024". */
export function formatCost(microUsd: number): string {
  if (microUsd > 0 && microUsd < SMALLEST) {
    return `menos de ${fractions.format(SMALLEST / 1_000_000)}`;
  }
  const value = microUsd / 1_000_000;
  return (value < 1 ? fractions : cents).format(value);
}

/** One line for the detail page: cost, tokens and the model. */
export function describeUsage(u: LlmUsage): string {
  const cost =
    u.costMicroUsd === null
      ? 'Custo desconhecido (modelo sem preço na tabela)'
      : `Custo estimado: ${formatCost(u.costMicroUsd)}`;
  const tokens = `${count.format(u.inputTokens)} tokens de entrada e ${count.format(u.outputTokens)} de saída`;
  return `${cost} · ${tokens} · ${u.model}`;
}

// The API's month is UTC: formatting it in UTC keeps "2026-12" from showing
// as November in a time zone behind UTC.
const monthName = new Intl.DateTimeFormat('pt-BR', {
  month: 'long',
  year: 'numeric',
  timeZone: 'UTC',
});

const counted = (n: number, one: string, many: string) =>
  `${count.format(n)} ${n === 1 ? one : many}`;

/** One line per month: "Dezembro de 2026: US$ 0,0036 em 2 gerações e 1 importação". */
export function describeMonth(m: MonthlyUsage): string {
  const [year, month] = m.month.split('-').map(Number);
  const name = monthName.format(new Date(Date.UTC(year, month - 1, 1)));
  const what = [
    m.generations > 0 ? counted(m.generations, 'geração', 'gerações') : '',
    m.imports > 0 ? counted(m.imports, 'importação', 'importações') : '',
    m.coverLetters > 0 ? counted(m.coverLetters, 'carta', 'cartas') : '',
    m.chatAnswers > 0 ? counted(m.chatAnswers, 'resposta do chat', 'respostas do chat') : '',
    m.questionRounds > 0
      ? counted(m.questionRounds, 'rodada de perguntas', 'rodadas de perguntas')
      : '',
  ].filter(Boolean);
  const list = what.length > 1 ? `${what.slice(0, -1).join(', ')} e ${what.at(-1)}` : what[0];
  const title = `${name[0].toUpperCase()}${name.slice(1)}`;
  const entries = m.generations + m.imports + m.coverLetters + m.chatAnswers + m.questionRounds;
  if (m.unknownCost === entries) {
    return `${title}: custo desconhecido em ${list}`; // not US$ 0,00
  }
  const unknown = m.unknownCost > 0 ? ` (${count.format(m.unknownCost)} sem custo conhecido)` : '';
  return `${title}: ${formatCost(m.costMicroUsd)} em ${list}${unknown}`;
}

/** "US$ 0,25 de US$ 1,00". */
export function describeBudget(u: MonthlyUsageList): string {
  return `${formatCost(u.spentMicroUsd)} de ${cents.format(u.limitMicroUsd / 1_000_000)}`;
}

/** What a chat conversation cost so far: "Esta conversa: US$ 0,0012 em 2 respostas". */
export function describeChat(answers: readonly LlmUsage[]): string {
  if (answers.length === 0) {
    return '';
  }
  const known = answers.filter((u) => u.costMicroUsd !== null);
  const total = known.reduce((sum, u) => sum + (u.costMicroUsd ?? 0), 0);
  const unknown = answers.length - known.length;
  const left = unknown > 0 ? ` (${count.format(unknown)} sem custo conhecido)` : '';
  return `Esta conversa: ${formatCost(total)} em ${counted(answers.length, 'resposta', 'respostas')}${left}`;
}
