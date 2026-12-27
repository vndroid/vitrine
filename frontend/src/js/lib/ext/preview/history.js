// An open preview is an entry of its own in the history of the browser, with the
// address of the folder. So the back button, or the gesture of a phone, closes
// the preview and does not leave the folder below it.
const win = global.window;
// How long to wait for the browser to go back: 10 times 100 ms and not 1000 ms
// at once. While a large preview is made, the page can't do anything else, and
// afterwards a single timer could end before the event that is already there.
const turns = 10;
const turnTime = 100;

let close = null; // closes the open preview
let leavingTimeoutId = null; // while the browser goes back from the entry

const isEntry = state => !!state && state.isPreview === true;

const push = state => {
    if (!isEntry(state)) {
        win.history.pushState({...state, isPreview: true}, '');
    }
};

const enter = fn => {
    close = fn;
    if (leavingTimeoutId === null) {
        push(win.history.state);
    }
};

// The state of an event is given, because in Safari the one of the history can
// still be the old one then.
const onLeft = state => {
    win.clearTimeout(leavingTimeoutId);
    leavingTimeoutId = null;
    if (close) {
        push(state); // the next preview was opened meanwhile
    } else if (isEntry(state)) {
        leave(); // eslint-disable-line no-use-before-define -- not yet, see goBack
    }
};

// A web page in a preview adds entries when its links are used. "back" only goes
// to the one before, so the entry of the folder is looked up where it can be.
// Older browsers go back once more for each of them.
const goBack = () => {
    const {navigation} = win;
    const entry = navigation?.entries()[navigation.currentEntry.index - 1];
    if (entry) {
        navigation.traverseTo(entry.key).finished.catch(() => null);
    } else {
        win.history.back();
    }
};

const waitForEvent = turn => {
    leavingTimeoutId = win.setTimeout(() => {
        if (turn < turns) {
            waitForEvent(turn + 1);
        } else {
            onLeft(win.history.state);
        }
    }, turnTime);
};

// Closed in another way: the entry has to go, too.
const leave = () => {
    close = null;
    if (leavingTimeoutId === null && isEntry(win.history.state)) {
        // there is no event if "back" stays in the entry
        waitForEvent(1);
        goBack();
    }
};

win.addEventListener('popstate', ({state}) => {
    if (leavingTimeoutId !== null) {
        onLeft(state);
    } else if (close && !isEntry(state)) {
        close();
    }
});
leave(); // the page was loaded again while a preview was open

export default {enter, leave};
