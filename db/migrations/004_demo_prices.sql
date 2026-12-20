-- setup.sql supplies the temporary demo_prices view inside its transaction.
UPDATE offers AS o SET price_cents = d.new_price
FROM demo_prices AS d
WHERE o.product_id = d.product_id AND o.seller_id = d.seller_id
  AND o.active AND o.price_cents = d.old_price
  AND d.new_price <> d.old_price;
