// Package secreview finds where a project takes something from outside and puts
// together the code behind each such entry, for a model to review. It gets
// plain values and gives plain values: it reads no file, asks no network and
// runs nothing.
//
// The project's text is data written by strangers. What goes on from here is
// in Packet, with the secrets hidden and every name bounded. Inventory still
// has the paths and the full names as the graph has them, since they are its
// keys: whoever shows one hides what is in it first.
//
// The code is read without its types and nothing is compiled, so some things
// are not known. Most of these are told, in Loose, Unread, Unsure or an entry
// without a Func. An inventory without entries means that none were found, not
// that there are none.
//
// What is not told:
//
//   - A call the language makes by itself has no name in the code: the String
//     and Error methods that fmt calls, a getter, a finalizer.
//   - A request sent by a variable (client.Get(url)) and a query put together by
//     a library's own methods (db.Where(text)) look like any other method and
//     are not among the dangerous places. The code itself is in the packet.
//   - A form of entry that is neither in the tables here nor of a framework
//     they name leaves a trace only when its code comes to a dangerous place
//     that no entry leads to.
//   - A secret broken up by signs that do not show is not found inside the code,
//     which is sent as it was written. In names and paths such signs are removed
//     before the secrets are looked for.
//
// What is told, and could be known with more work: middleware that a loop or a
// helper with parameters puts together, the initial values of a class's fields
// and its parent class, and which function of a Fiber route is the handler,
// since two versions of it differ in the order.
package secreview
