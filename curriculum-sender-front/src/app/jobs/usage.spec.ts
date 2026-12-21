import { describeUsage, formatCost } from './usage';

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
