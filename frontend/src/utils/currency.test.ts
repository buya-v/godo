import { formatCurrency } from './currency';


describe('formatCurrency', () => {
  it('should format a number as USD', () => {
    expect(formatCurrency(1000)).toBe('$1,000.00');
  });

  it('should format a number with cents', () => {
    expect(formatCurrency(1234.56)).toBe('$1,234.56');
  });

  it('should format zero correctly', () => {
    expect(formatCurrency(0)).toBe('$0.00');
  });
});