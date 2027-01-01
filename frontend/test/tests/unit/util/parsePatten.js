import scar from 'scar';
import util from '../../../../src/js/lib/util/index.js';

const {test, assert, insp} = scar;
const {parsePattern} = util;

test('util.parsePattern()', () => {
    assert.equal(typeof parsePattern, 'function', 'is function');

    [
        ['', false, ''],
        [' ', false, '\\ '],
        ['a', false, 'a'],
        ['ä', false, 'ä'],
        ['á', false, 'á'],
        ['*', false, '\\*'],
        ['ab', false, 'ab'],
        ['rea', false, 'rea'],
        ['re:', false, 're:'],
        ['re:a', false, 're:a'],
        ['a b', false, 'a\\ b'],
        ['ab c', false, 'ab\\ c'],
        [' a ', false, '\\ a\\ '],

        ['', true, ''],
        [' ', true, ''],
        ['a', true, 'a'],
        ['ä', true, 'ä'],
        ['á', true, 'á'],
        ['*', true, '\\*'],
        ['ab', true, 'a.*?b'],
        ['rea', true, 'r.*?e.*?a'],
        [' re:', true, 'r.*?e.*?:'],
        ['are:', true, 'a.*?r.*?e.*?:'],
        ['re:', true, ''],
        ['re:a', true, 'a'],
        ['a b', true, 'a|b'],
        ['ab c', true, 'a.*?b|c'],
        [' a ', true, 'a'],
        ['🦊', true, '🦊'],
        ['𠮷野 a.', true, '𠮷.*?野|a.*?\\.']
    ].forEach(([pattern, advanced, exp], idx) => {
        assert.equal(parsePattern(pattern, advanced), exp, `fix#${idx} - (${insp(pattern)}, ${insp(advanced)}) -> ${insp(exp)}`);
    });
});
