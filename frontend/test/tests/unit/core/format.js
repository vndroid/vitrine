import scar from 'scar';
import format from '../../../../src/js/lib/core/format.js';

const {test, assert} = scar;

test('core.format', () => {
    assert.equal(typeof format, 'object');
    assert.deepEqual(Object.keys(format).sort(), ['setDefaultMetric', 'formatSize', 'setDefaultDateFormat', 'formatDate', 'formatDuration'].sort());
    assert.equal(typeof format.setDefaultMetric, 'function');
    assert.equal(typeof format.formatSize, 'function');
    assert.equal(typeof format.setDefaultDateFormat, 'function');
    assert.equal(typeof format.formatDate, 'function');
});

test('core.format.formatDuration', () => {
    for (const [seconds, want] of [
        [0, '0:00'],
        [5.9, '0:05'],
        [205, '3:25'],
        [3599.99, '59:59'],
        [3600, '1:00:00'],
        [3905, '1:05:05'],
        [360000, '100:00:00'],
        [NaN, ''],
        [Infinity, ''],
        [undefined, '']
    ]) {
        assert.equal(format.formatDuration(seconds), want, String(seconds));
    }
});
