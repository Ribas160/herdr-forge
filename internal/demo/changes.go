package demo

import (
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

const (
	promoHead       = "6b0c2f9d4e1a7c3b5d8f0a2c4e6b8d0f1a3c5e7b"
	wishlistHead    = "3c5a7e1f9b2d4c6e8a0b1d3f5a7c9e1b3d5f7a9c"
	bannerFile      = "promo-banner.png"
	shareDialogFile = "share-dialog.png"
)

const promoServiceDiff = `@@ -80,9 +80,11 @@ final class PromoCodeService
     public function remove(Cart $cart, string $code): void
     {
         $promo = $this->repository->findActive($cart->id(), $code);
 
-        $this->db->transaction(function () use ($cart, $promo) {
-            $cart->detachPromo($promo);
-            $this->totals->recalculate($cart);
-        });
+        $this->db->transaction(function () use ($cart, $promo) {
+            $cart->detachPromo($promo);
+        });
+
+        $this->totals->recalculate($cart);
+        $this->events->dispatch(new PromoRemoved($cart->id(), $code));
     }
@@ -131,6 +133,12 @@ final class PromoCodeService
         return $this->repository->countActive($cart->id());
     }
 
+    public function hasActivePromos(Cart $cart): bool
+    {
+        return $this->countActive($cart) > 0;
+    }
+
     private function guard(Cart $cart): void
     {
         $this->locks->assertUnlocked($cart->id());
`

const cartTotalsDiff = `@@ -40,9 +40,13 @@ final class CartTotals
     public function recalculate(Cart $cart): void
     {
         $subtotal = $this->subtotal($cart);
-        $discount = $this->cachedDiscount[$cart->id()] ?? 0;
+        $discount = $cart->hasActivePromos()
+            ? $this->discounts->for($cart)
+            : 0;
+
+        unset($this->cachedDiscount[$cart->id()]);
 
         $cart->setTotals(new Totals($subtotal, $discount));
     }
`

const totalsTestDiff = `@@ -0,0 +1,15 @@
+<?php
+
+declare(strict_types=1);
+
+namespace Acme\Shop\Tests\Cart;
+
+final class CartTotalsTest extends TestCase
+{
+    public function testRemovingLastPromoClearsDiscount(): void
+    {
+        $cart = $this->cartWithPromo('SAVE10');
+        $this->promos->remove($cart, 'SAVE10');
+
+        self::assertSame(0, $cart->totals()->discount());
+    }
`

const cartControllerDiff = `@@ -12,9 +12,6 @@ final class CartController
     public function removePromo(Request $request, string $code): Response
     {
-        if (!$this->features->enabled('promo-remove')) {
-            return $this->notFound();
-        }
         $this->promos->remove($this->cart($request), $code);
 
         return $this->redirectToCart();
     }
`

const shareDiff = `@@ -12,10 +12,14 @@ export async function shareWishlist(id: string): Promise<ShareLink> {
   const wishlist = await wishlists.find(id);
   assertOwner(wishlist);
 
-  const token = randomToken(16);
+  const token = randomToken(32);
+  const expiresAt = addDays(new Date(), 30);
 
-  await links.save({ wishlist: id, token });
+  await links.save({ wishlist: id, token, expiresAt });
+  audit.log('wishlist.shared', { wishlist: id });
 
   return { url: shareUrl(token), expiresAt };
 }
`

const shareTestDiff = `@@ -0,0 +1,8 @@
+import { shareWishlist } from './share';
+
+test('a shared link expires after 30 days', async () => {
+  const link = await shareWishlist('w1');
+
+  expect(daysUntil(link.expiresAt)).toBe(30);
+});
+
`

func gitlabChanges() map[forge.Ref]forge.Changes {
	ref := forge.Ref{Repo: "acme/shop", Number: 479}
	page := gitlabMRURL(ref.Repo, ref.Number) + "/diffs"
	anchor := func(path string) string { return page + "#" + sha1Hex(path) }
	banner := forge.ChangedFile{
		OldPath: "public/img/" + bannerFile, NewPath: "public/img/" + bannerFile, Status: forge.FileAdded, Binary: true,
		URL:      anchor("public/img/" + bannerFile),
		ImageURL: fmt.Sprintf("https://%s/%s/-/raw/%s/public/img/%s", GitLabHost, ref.Repo, promoHead, bannerFile),
	}

	return map[forge.Ref]forge.Changes{ref: {
		Total: 5,
		URL:   page,
		Files: []forge.ChangedFile{
			textFile(forge.FileModified, "src/Cart/PromoCodeService.php", "", promoServiceDiff, anchor),
			textFile(forge.FileModified, "src/Cart/CartTotals.php", "", cartTotalsDiff, anchor),
			textFile(forge.FileAdded, "tests/Cart/CartTotalsTest.php", "", totalsTestDiff, anchor),
			textFile(forge.FileRenamed, "src/Http/Controller/CartController.php", "src/Http/CartController.php", cartControllerDiff, anchor),
			banner,
		},
	}}
}

func githubChanges() map[forge.Ref]forge.Changes {
	ref := forge.Ref{Repo: "acme/shop", Number: 214}
	page := githubPRURL(ref.Repo, ref.Number) + "/files"
	anchor := func(path string) string { return page + "#diff-" + sha256Hex(path) }
	dialog := forge.ChangedFile{
		OldPath: "docs/img/" + shareDialogFile, NewPath: "docs/img/" + shareDialogFile, Status: forge.FileAdded, Binary: true,
		URL:      anchor("docs/img/" + shareDialogFile),
		ImageURL: fmt.Sprintf("https://%s/%s/raw/%s/docs/img/%s", GitHubHost, ref.Repo, wishlistHead, shareDialogFile),
	}

	return map[forge.Ref]forge.Changes{ref: {
		URL: page,
		Files: []forge.ChangedFile{
			textFile(forge.FileModified, "app/wishlist/share.ts", "", shareDiff, anchor),
			textFile(forge.FileAdded, "app/wishlist/share.test.ts", "", shareTestDiff, anchor),
			dialog,
		},
	}}
}

func textFile(status forge.FileStatus, path, oldPath, diff string, anchor func(string) string) forge.ChangedFile {
	hunks := forge.ParseDiff(diff)
	added, removed := forge.CountLines(hunks)

	if oldPath == "" {
		oldPath = path
	}

	return forge.ChangedFile{
		OldPath: oldPath, NewPath: path, Status: status, Additions: added, Deletions: removed, Hunks: hunks, URL: anchor(path),
	}
}

func sha1Hex(text string) string {
	sum := sha1.Sum([]byte(text))

	return hex.EncodeToString(sum[:])
}

func sha256Hex(text string) string {
	sum := sha256.Sum256([]byte(text))

	return hex.EncodeToString(sum[:])
}

// Changes answers the showcase MR/PR; the others have no made-up diff and say so, like a forge error would.
func (p *Provider) Changes(_ context.Context, ref forge.Ref) (forge.Changes, error) {
	changes, ok := p.changes[ref]

	if !ok {
		return forge.Changes{}, fmt.Errorf("%s %d: %w", ref.Repo, ref.Number, errNotFound)
	}

	return changes, nil
}
