import { MonthlyUsage } from '../api/api.models';
import { describeChat, describeMonth, describeUsage, formatCost } from './usage';

describe('formatCost', () => {
  it.each([
    [2400, 'US$ 0,0024'],
    [42000, 'US$ 0,042'],
    [440, 'US$ 0,0004'],
    [1234567, 'US$ 1,23'],
    [10, 'menos de US$ 0,0001'],
    [0, 'US$ 0,00'],
  ])('%i millionths → %s', (micro, text) => {
    expect(formatCost(micro).replace(/\s/g, ' ')).toBe(text);
  });
});

describe('describeUsage', () => {
  it('shows the cost, the tokens and the model', () => {
    const text = describeUsage({
      model: 'claude-haiku-5-5',
      inputTokens: 9000,
      outputTokens: 3000,
      costMicroUsd: 2400,
    }).replace(/\s/g, ' ');

    expect(text).toBe(
      'Custo estimado: US$ 0,0024 · 9.000 tokens de entrada e 3.000 de saída · claude-haiku-5-5',
    );
  });

  it('says when the price of the model is not known', () => {
    const text = describeUsage({
      model: 'claude-future-9',
      inputTokens: 100,
      outputTokens: 10,
      costMicroUsd: null,
    });

    expect(text).toContain('Custo desconhecido');
    expect(text).toContain('100 tokens de entrada');
  });
});

describe('describeMonth', () => {
  const month = (m: Partial<MonthlyUsage>): MonthlyUsage => ({
    month: '2026-12',
    generations: 0,
    imports: 0,
    coverLetters: 0,
    chatAnswers: 0,
    questionRounds: 0,
    inputTokens: 0,
    outputTokens: 0,
    costMicroUsd: 0,
    unknownCost: 0,
    ...m,
  });
  const text = (m: Partial<MonthlyUsage>) => describeMonth(month(m)).replace(/\s/g, ' ');

  it('counts chat answers too', () => {
    expect(text({ imports: 1, chatAnswers: 3, costMicroUsd: 3000 })).toBe(
      'Dezembro de 2026: US$ 0,003 em 1 importação e 3 respostas do chat',
    );
  });

  it('counts rounds of questions too', () => {
    expect(text({ generations: 1, questionRounds: 2, costMicroUsd: 3000 })).toBe(
      'Dezembro de 2026: US$ 0,003 em 1 geração e 2 rodadas de perguntas',
    );
    expect(text({ questionRounds: 1, unknownCost: 1 })).toBe(
      'Dezembro de 2026: custo desconhecido em 1 rodada de perguntas',
    );
  });

  it('counts cover letters too', () => {
    expect(text({ generations: 1, coverLetters: 2, costMicroUsd: 3000 })).toBe(
      'Dezembro de 2026: US$ 0,003 em 1 geração e 2 cartas',
    );
    expect(text({ coverLetters: 1, unknownCost: 1 })).toBe(
      'Dezembro de 2026: custo desconhecido em 1 carta',
    );
  });

  it('names the month and counts what was spent on', () => {
    expect(text({ generations: 2, imports: 1, costMicroUsd: 3550 })).toBe(
      'Dezembro de 2026: US$ 0,0036 em 2 gerações e 1 importação',
    );
  });

  it('uses the singular and leaves out what did not happen', () => {
    expect(text({ month: '2026-01', generations: 1, costMicroUsd: 2400 })).toBe(
      'Janeiro de 2026: US$ 0,0024 em 1 geração',
    );
    expect(text({ imports: 2, costMicroUsd: 1150 })).toBe(
      'Dezembro de 2026: US$ 0,0012 em 2 importações',
    );
  });

  // The month comes from the API in UTC: it must not shift to November in
  // a time zone behind UTC (e.g. São Paulo).
  it('does not shift the month with the time zone', () => {
    expect(text({ month: '2026-12', generations: 1 })).toMatch(/^Dezembro de 2026/);
  });

  // US$ 0,00 would read as "it was free".
  it('does not show a zero total when no cost of the month is known', () => {
    expect(text({ generations: 1, unknownCost: 1 })).toBe(
      'Dezembro de 2026: custo desconhecido em 1 geração',
    );
  });

  it('says how many have no known cost, so the total is not taken as complete', () => {
    expect(text({ generations: 2, costMicroUsd: 2400, unknownCost: 1 })).toBe(
      'Dezembro de 2026: US$ 0,0024 em 2 gerações (1 sem custo conhecido)',
    );
  });
});

describe('describeChat', () => {
  const answer = (costMicroUsd: number | null) => ({
    model: 'claude-haiku-5-5',
    inputTokens: 4000,
    outputTokens: 200,
    costMicroUsd,
  });

  it('sums what the conversation cost', () => {
    expect(describeChat([answer(500), answer(700)]).replace(/\s/g, ' ')).toBe(
      'Esta conversa: US$ 0,0012 em 2 respostas',
    );
  });

  it('says when part of it has no known cost', () => {
    expect(describeChat([answer(500), answer(null)]).replace(/\s/g, ' ')).toBe(
      'Esta conversa: US$ 0,0005 em 2 respostas (1 sem custo conhecido)',
    );
  });

  it('is empty before the first answer', () => {
    expect(describeChat([])).toBe('');
  });
});
