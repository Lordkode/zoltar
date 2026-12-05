// Package internal réserve l'emplacement des détails du module noyau (AD-1) :
// sessions et transactions OAuth y arrivent avec la story 1.4. Seul le code
// sous internal/noyau/ peut l'importer (règle internal de Go, vérifiée aussi
// par internal/archtest).
package internal
