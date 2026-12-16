---
id: UC-001
title: Place an order
primary_actor: customer
---
# UC-001 Place an order

## Goal
The customer wants to buy the items collected in the basket and know when they will arrive.

## Actors
- customer (primary)
- payment-provider

## Preconditions
- The basket holds at least one item.
- Every item in the basket is in stock.

## Main flow
1. The customer confirms the contents of the basket.
2. The shop states the total price, including delivery.
3. The customer chooses a delivery address.
4. The customer chooses a payment method.
5. The payment provider confirms the payment.
6. The shop confirms the order.
7. The shop states the expected delivery date.

## Alternative flows
- 2a. The order would be worth less than the minimum order value: the shop tells the customer how much is missing, and the use case ends.
- 5a. The payment provider declines the payment: the shop asks the customer for another payment method, and the flow continues at step 4.

## Postconditions
- The order is recorded as paid.
- The ordered items are reserved for the customer.

## Business rules
- BR-001
- BR-002
