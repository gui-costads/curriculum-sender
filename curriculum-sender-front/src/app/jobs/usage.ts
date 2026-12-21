import { TailoredUsage } from '../api/api.models';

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
export function describeUsage(u: TailoredUsage): string {
  const cost =
    u.costMicroUsd === null
      ? 'Custo desconhecido (modelo sem preço na tabela)'
      : `Custo estimado: ${formatCost(u.costMicroUsd)}`;
  const tokens = `${count.format(u.inputTokens)} tokens de entrada e ${count.format(u.outputTokens)} de saída`;
  return `${cost} · ${tokens} · ${u.model}`;
}
