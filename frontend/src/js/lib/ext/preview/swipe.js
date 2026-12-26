import util from '../../util/index.js';
const {includes} = util;
const win = global.window;


const minDistance = 60; // in px, the content springs back when it is less
const slop = 6; // until the direction is known
const edge = 24; // a swipe from the edge of the screen belongs to the system
const duration = 150; // in ms

// The gestures of a player and the buttons are their own.
const ignored = '#pv-bottombar, #pv-checksum, audio, video';

const isWide = (el, overlay) => {
    for (let node = el; node && node !== overlay; node = node.parentElement) {
        if (node.scrollWidth > node.clientWidth + 1 &&
            includes(['auto', 'scroll'], win.getComputedStyle(node).overflowX)) {
            return true;
        }
    }
    return false;
};

const isZoomed = () => !!win.visualViewport && win.visualViewport.scale > 1.01;

const hasSelection = overlay => {
    const selection = win.getSelection();
    return !selection.isCollapsed && overlay.contains(selection.anchorNode);
};

const isStill = () => !!win.matchMedia && win.matchMedia('(prefers-reduced-motion: reduce)').matches;

// Swipes on a touch screen: the container follows the finger, and leaves to
// make room for the next file (move(1), to the left) or the previous one
// (move(-1)). Touches in an iframe (a PDF, a web page) never get here. The
// style sheet keeps the browser from panning sideways ("touch-action").
const watch = (overlay, container, {canMove, move}) => {
    let start = null; // of the touch that can be a swipe
    let leaving = null; // the container is on its way out

    const place = (x, isAnimated) => {
        container.style.transition = isAnimated ? `transform ${duration}ms ease-out` : '';
        container.style.transform = x ? `translateX(${x}px)` : '';
    };

    const finish = () => {
        if (leaving) {
            const {delta, timeoutId} = leaving;
            win.clearTimeout(timeoutId);
            leaving = null;
            place(0);
            move(delta);
        }
    };

    const release = isDone => {
        const swipe = start;
        start = null;
        if (!swipe || !swipe.isSwipe) {
            return;
        }
        if (!isDone || Math.abs(swipe.x) < minDistance || !canMove()) {
            place(0, true);
            return;
        }
        const delta = swipe.x < 0 ? 1 : -1;
        place(-delta * overlay.clientWidth, true);
        leaving = {delta, timeoutId: win.setTimeout(finish, isStill() ? 0 : duration)};
    };

    const onStart = ev => {
        finish(); // the next swipe does not have to wait
        release(false); // a second finger
        const {clientX, clientY} = ev.touches[0];
        const target = ev.target.closest ? ev.target : ev.target.parentElement;
        if (ev.touches.length === 1 && canMove() && !isZoomed() &&
            clientX >= edge && clientX <= win.document.documentElement.clientWidth - edge &&
            !target.closest(ignored) && !isWide(target, overlay)) {
            start = {clientX, clientY, x: 0, isSwipe: false};
        }
    };

    const onMove = ev => {
        if (!start) {
            return;
        }
        const x = ev.touches[0].clientX - start.clientX;
        const y = ev.touches[0].clientY - start.clientY;
        if (!start.isSwipe) {
            if (Math.max(Math.abs(x), Math.abs(y)) < slop) {
                return;
            }
            if (Math.abs(x) < 1.5 * Math.abs(y) || hasSelection(overlay)) {
                start = null; // scrolls, or changes the selection
                return;
            }
            start.isSwipe = true;
        }
        if (ev.cancelable) {
            ev.preventDefault(); // blocks of code allow to pan sideways, see isWide
        }
        start.x = x;
        place(x);
    };

    // one finger moves a zoomed page in all directions
    const onZoom = () => overlay.classList.toggle('zoomed', isZoomed());

    if (win.visualViewport) {
        win.visualViewport.addEventListener('resize', onZoom);
        onZoom();
    }
    overlay.addEventListener('touchstart', onStart, {passive: true});
    overlay.addEventListener('touchmove', onMove, {passive: false});
    overlay.addEventListener('touchend', () => release(true));
    overlay.addEventListener('touchcancel', () => release(false));
};

export default {watch};
