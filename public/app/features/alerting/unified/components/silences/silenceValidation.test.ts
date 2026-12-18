import { MatcherOperator } from 'app/plugins/datasource/alertmanager/types';

import { type MatcherFieldValue } from '../../types/silence-form';

import {
  findDuplicateMatchers,
  isLongSilence,
  validateComment,
  validateDuration,
  validateMatcherRegex,
} from './silenceValidation';

const matcher = (name: string, value: string, operator = MatcherOperator.equal): MatcherFieldValue => ({
  name,
  value,
  operator,
});

describe('validateDuration', () => {
  it.each(['', '   ', 'abc', '0m'])('rejects %p', (value) => {
    expect(validateDuration(value)).toEqual(expect.any(String));
  });

  it.each(['1m', '2h', '1d 4h', '1y'])('accepts %p', (value) => {
    expect(validateDuration(value)).toBeUndefined();
  });

  it('rejects a duration longer than one year', () => {
    expect(validateDuration('2y')).toBe('Duration must be at most 1 year');
  });

  it('rejects a duration shorter than one minute', () => {
    expect(validateDuration('30s')).toBe('Duration must be at least 1 minute');
  });
});

describe('validateMatcherRegex', () => {
  it('rejects an invalid regex with =~', () => {
    expect(validateMatcherRegex(matcher('job', 'foo(', MatcherOperator.regex))).toBe('Invalid regular expression');
  });

  it('rejects an invalid regex with !~', () => {
    expect(validateMatcherRegex(matcher('job', 'foo(', MatcherOperator.notRegex))).toBe('Invalid regular expression');
  });

  it('accepts a valid regex', () => {
    expect(validateMatcherRegex(matcher('job', 'foo.*', MatcherOperator.regex))).toBeUndefined();
  });

  it('does not check the value of an equality matcher', () => {
    expect(validateMatcherRegex(matcher('job', 'foo(', MatcherOperator.equal))).toBeUndefined();
    expect(validateMatcherRegex(matcher('job', 'foo(', MatcherOperator.notEqual))).toBeUndefined();
  });
});

describe('findDuplicateMatchers', () => {
  it('returns the index of a later identical matcher', () => {
    expect(findDuplicateMatchers([matcher('severity', 'warning'), matcher('severity', 'warning')])).toEqual([1]);
  });

  it('treats a different operator as a different matcher', () => {
    expect(
      findDuplicateMatchers([matcher('severity', 'warning'), matcher('severity', 'warning', MatcherOperator.regex)])
    ).toEqual([]);
  });

  it('ignores empty rows', () => {
    expect(findDuplicateMatchers([matcher('', ''), matcher('', ''), matcher('severity', 'warning')])).toEqual([]);
  });

  it('returns every later duplicate, not the first occurrence', () => {
    expect(findDuplicateMatchers([matcher('a', '1'), matcher('b', '2'), matcher('a', '1'), matcher('a', '1')])).toEqual(
      [2, 3]
    );
  });
});

describe('isLongSilence', () => {
  it('flags a silence longer than 30 days', () => {
    expect(isLongSilence('31d')).toBe(true);
  });

  it('does not flag a silence of 2 hours', () => {
    expect(isLongSilence('2h')).toBe(false);
  });

  it('does not flag exactly 30 days', () => {
    expect(isLongSilence('30d')).toBe(false);
  });

  it('does not flag an unparseable duration', () => {
    expect(isLongSilence('abc')).toBe(false);
  });
});

describe('validateComment', () => {
  it.each(['', 'ab', '   ', '  a '])('rejects %p', (value) => {
    expect(validateComment(value)).toEqual(expect.any(String));
  });

  it('accepts 3 characters', () => {
    expect(validateComment('abc')).toBeUndefined();
  });

  it('rejects more than 1024 characters', () => {
    expect(validateComment('a'.repeat(1025))).toEqual(expect.any(String));
  });
});
