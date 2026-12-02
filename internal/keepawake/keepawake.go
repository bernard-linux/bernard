// Package keepawake empêche la mise en veille pendant que l'agent attend le
// nouvel ordinateur ou envoie les données : une machine endormie disparaît du
// réseau et la migration s'arrête.
//
// Sous Linux, un processus enfant « systemd-inhibit … cat » tient le verrou
// de logind. Son entrée standard est un tube ouvert par l'agent : si l'agent
// se termine, même brutalement, le tube se ferme, cat s'arrête et le verrou
// est rendu. Aucun réglage du système n'est modifié.
//
// Sous Windows, SetThreadExecutionState tient la machine éveillée tant que
// le verrou est posé.
package keepawake
