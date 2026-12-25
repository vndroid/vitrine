import scar from 'scar';
import util from '../../../../src/js/lib/util/index.js';

const {test, assert} = scar;
const {dom, asButton} = util;
const win = global.window;

test('util.asButton makes a button for the keyboard', () => {
    let clicks = 0;
    const $el = asButton(dom('<div><input/></div>'), 'close').on('click', () => {
        clicks += 1;
    });
    const press = (el, key, more) => {
        const ev = new win.KeyboardEvent('keydown', {key, bubbles: true, cancelable: true, ...more});
        el.dispatchEvent(ev);
        return ev.defaultPrevented;
    };
    assert.deepEqual([$el.attr('role'), $el.attr('tabindex'), $el.attr('class')], ['button', '0', 'l10n_al-close']);
    assert.ok(press($el[0], 'Enter') && press($el[0], ' '));
    assert.equal(clicks, 2);
    assert.ok(press($el[0], ' ', {repeat: true}), 'the page does not scroll');
    assert.ok(!press($el[0], 'Enter', {ctrlKey: true}) && !press($el[0], 'a') && !press($el.find('input')[0], ' '));
    assert.equal(clicks, 2);
});
