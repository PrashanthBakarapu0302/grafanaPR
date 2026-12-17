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
  it.each(['', 'abc', '0m'])('rejects %p', (value) => {
    expect(validateDuration(value)).toEqual(expect.any(String));
  });

  it.each(['1m', '1y', '2h', '1d 4h'])('accepts %p', (value) => {
    expect(validateDuration(value)).toBeUndefined();
  });

  it('rejects durations above one year', () => {
    expect(validateDuration('2y')).toEqual(expect.any(String));
  });

  it('rejects durations below one minute', () => {
    expect(validateDuration('30s')).toEqual(expect.any(String));
  });
});

describe('validateMatcherRegex', () => {
  it('rejects an invalid regex for =~', () => {
    expect(validateMatcherRegex(matcher('job', 'foo(', MatcherOperator.regex))).toEqual(expect.any(String));
  });

  it('rejects an invalid regex for !~', () => {
    expect(validateMatcherRegex(matcher('job', 'foo(', MatcherOperator.notRegex))).toEqual(expect.any(String));
  });

  it('accepts a valid regex for =~', () => {
    expect(validateMatcherRegex(matcher('job', 'foo.*', MatcherOperator.regex))).toBeUndefined();
  });

  it('does not check the value for exact operators', () => {
    expect(validateMatcherRegex(matcher('job', 'foo(', MatcherOperator.equal))).toBeUndefined();
    expect(validateMatcherRegex(matcher('job', 'foo(', MatcherOperator.notEqual))).toBeUndefined();
  });
});

describe('findDuplicateMatchers', () => {
  it('returns the index of the later identical matcher', () => {
    const matchers = [matcher('severity', 'critical'), matcher('severity', 'critical')];
    expect(findDuplicateMatchers(matchers)).toEqual([1]);
  });

  it('treats the same name and value with a different operator as distinct', () => {
    const matchers = [matcher('severity', 'critical'), matcher('severity', 'critical', MatcherOperator.notEqual)];
    expect(findDuplicateMatchers(matchers)).toEqual([]);
  });

  it('ignores empty rows', () => {
    const matchers = [matcher('', ''), matcher('', ''), matcher('team', 'a')];
    expect(findDuplicateMatchers(matchers)).toEqual([]);
  });

  it('returns no duplicates for a unique list', () => {
    expect(findDuplicateMatchers([matcher('a', '1'), matcher('b', '2')])).toEqual([]);
  });
});

describe('isLongSilence', () => {
  it('is true for a 31-day silence', () => {
    expect(isLongSilence('31d')).toBe(true);
  });

  it('is false for a 2-hour silence', () => {
    expect(isLongSilence('2h')).toBe(false);
  });

  it('is false for exactly 30 days', () => {
    expect(isLongSilence('30d')).toBe(false);
  });

  it('is false for an unparseable value', () => {
    expect(isLongSilence('')).toBe(false);
  });
});

describe('validateComment', () => {
  it.each(['', 'ab', '   ', '  a '])('rejects %p', (value) => {
    expect(validateComment(value)).toEqual(expect.any(String));
  });

  it('accepts three characters', () => {
    expect(validateComment('abc')).toBeUndefined();
  });

  it('rejects more than 1024 characters after trimming', () => {
    expect(validateComment('a'.repeat(1025))).toEqual(expect.any(String));
    expect(validateComment('a'.repeat(1024))).toBeUndefined();
  });
});
